package learning

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Roles, from most to least access. Superadmins run the platform and belong
// to no organization; everyone else belongs to exactly one.
const (
	RoleSuperadmin = "superadmin"
	RoleAdmin      = "admin"   // builds courses, branding, people, reports
	RoleManager    = "manager" // views reports and learner records
	RoleLearner    = "learner" // takes courses
)

var (
	ErrEmailTaken     = errors.New("an account with that email already exists")
	ErrBadCredentials = errors.New("incorrect email or password")
	ErrInvalidLink    = errors.New("this link is invalid or has expired")
)

const (
	SessionTTL     = 7 * 24 * time.Hour
	InviteTTL      = 7 * 24 * time.Hour
	MinPasswordLen = 10
)

// User is an account. Hashes are stored but never returned by the API.
type User struct {
	ID           string     `json:"id"`
	OrgID        string     `json:"org_id,omitempty"`
	Email        string     `json:"email"`
	Name         string     `json:"name"`
	EmployeeID   string     `json:"employee_id,omitempty"`
	Role         string     `json:"role"`
	Disabled     bool       `json:"disabled,omitempty"`
	PasswordHash string     `json:"password_hash,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	LastLoginAt  *time.Time `json:"last_login_at,omitempty"`
}

// UserView is what the API returns for a user.
type UserView struct {
	ID          string     `json:"id"`
	OrgID       string     `json:"org_id,omitempty"`
	Email       string     `json:"email"`
	Name        string     `json:"name"`
	EmployeeID  string     `json:"employee_id,omitempty"`
	Role        string     `json:"role"`
	Disabled    bool       `json:"disabled,omitempty"`
	Pending     bool       `json:"pending,omitempty"` // invited, no password yet
	CreatedAt   time.Time  `json:"created_at"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
}

func (u *User) View() UserView {
	return UserView{
		ID: u.ID, OrgID: u.OrgID, Email: u.Email, Name: u.Name, EmployeeID: u.EmployeeID,
		Role: u.Role, Disabled: u.Disabled, Pending: u.PasswordHash == "",
		CreatedAt: u.CreatedAt, LastLoginAt: u.LastLoginAt,
	}
}

// Learner is the identity recorded on enrollments.
func (u *User) Learner() Learner {
	return Learner{Name: u.Name, Email: u.Email, EmployeeID: u.EmployeeID}
}

// Session is a sign-in session or a one-time invite/reset link. ID is the
// SHA-256 of the secret token, so a leaked database can't be used to log in.
type Session struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Kind      string    `json:"kind"` // session | invite
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

func ValidRole(r string) bool {
	switch r {
	case RoleSuperadmin, RoleAdmin, RoleManager, RoleLearner:
		return true
	}
	return false
}

func newToken() (token, id string) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func checkPassword(p string) error {
	if len([]rune(p)) < MinPasswordLen {
		return fmt.Errorf("use at least %d characters for the password", MinPasswordLen)
	}
	return nil
}

// CountUsers reports how many accounts exist (0 means first-run setup).
func (db *DB) CountUsers() int {
	rows, err := db.s.list(tUsers, query{})
	if err != nil {
		return 0
	}
	return len(rows)
}

func (db *DB) GetUser(id string) (*User, error) {
	raw, err := db.s.get(tUsers, id)
	if err != nil {
		return nil, err
	}
	return decodeAs[User](raw)
}

func (db *DB) userByEmail(email string) (*User, error) {
	rows, err := db.s.list(tUsers, query{Email: strings.ToLower(strings.TrimSpace(email))})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return decodeAs[User](rows[0])
}

// ListUsers returns an org's accounts, or every account when orgID is empty.
func (db *DB) ListUsers(orgID string) []*User {
	rows, err := db.s.list(tUsers, query{OrgID: orgID})
	if err != nil {
		return []*User{}
	}
	out := decodeAll[User](rows)
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// CreateUser adds an account. With an empty password it returns an invite
// token the person uses to choose their own password.
func (db *DB) CreateUser(u User, password string) (*User, string, error) {
	u.Name = strings.TrimSpace(u.Name)
	u.Email = strings.ToLower(strings.TrimSpace(u.Email))
	u.EmployeeID = strings.TrimSpace(u.EmployeeID)
	if u.Name == "" || !strings.Contains(u.Email, "@") {
		return nil, "", fmt.Errorf("a name and a valid email are required")
	}
	if !ValidRole(u.Role) {
		return nil, "", fmt.Errorf("unknown role %q", u.Role)
	}
	if u.Role == RoleSuperadmin {
		u.OrgID = ""
	} else if _, err := db.GetOrg(u.OrgID); err != nil {
		return nil, "", fmt.Errorf("organization %q not found", u.OrgID)
	}
	if _, err := db.userByEmail(u.Email); err == nil {
		return nil, "", ErrEmailTaken
	}
	if password != "" {
		if err := checkPassword(password); err != nil {
			return nil, "", err
		}
		h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return nil, "", err
		}
		u.PasswordHash = string(h)
	}
	now := time.Now().UTC()
	u.ID = NewID("usr_")
	u.CreatedAt, u.UpdatedAt = now, now
	r, err := userRecord(&u)
	if err != nil {
		return nil, "", err
	}
	if err := db.s.put(tUsers, r); err != nil {
		return nil, "", err
	}
	invite := ""
	if password == "" {
		if invite, err = db.NewInvite(u.ID); err != nil {
			return nil, "", err
		}
	}
	return &u, invite, nil
}

// UpdateUser applies fn to an account atomically.
func (db *DB) UpdateUser(id string, fn func(u *User) error) (*User, error) {
	var out *User
	err := db.s.update(tUsers, id, func(cur json.RawMessage) (record, error) {
		u, err := decodeAs[User](cur)
		if err != nil {
			return record{}, err
		}
		if err := fn(u); err != nil {
			return record{}, err
		}
		u.UpdatedAt = time.Now().UTC()
		out = u
		return userRecord(u)
	})
	return out, err
}

// SetPassword changes a password and signs the user out everywhere.
func (db *DB) SetPassword(userID, password string) error {
	if err := checkPassword(password); err != nil {
		return err
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if _, err := db.UpdateUser(userID, func(u *User) error {
		u.PasswordHash = string(h)
		return nil
	}); err != nil {
		return err
	}
	db.RevokeSessions(userID, "")
	return nil
}

// dummyHash keeps login timing similar for unknown emails.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("not-a-real-password"), bcrypt.DefaultCost)

// Authenticate checks an email and password.
func (db *DB) Authenticate(email, password string) (*User, error) {
	u, err := db.userByEmail(email)
	if err != nil || u.PasswordHash == "" {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return nil, ErrBadCredentials
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return nil, ErrBadCredentials
	}
	if u.Disabled {
		return nil, fmt.Errorf("this account is disabled — contact your training administrator")
	}
	now := time.Now().UTC()
	if updated, err := db.UpdateUser(u.ID, func(x *User) error { x.LastLoginAt = &now; return nil }); err == nil {
		u = updated
	}
	return u, nil
}

func (db *DB) newSession(userID, kind string, ttl time.Duration) (string, error) {
	token, id := newToken()
	now := time.Now().UTC()
	s := &Session{ID: id, UserID: userID, Kind: kind, CreatedAt: now, ExpiresAt: now.Add(ttl)}
	r, err := sessionRecord(s)
	if err != nil {
		return "", err
	}
	if err := db.s.put(tSessions, r); err != nil {
		return "", err
	}
	_ = db.s.purgeExpired(tSessions, now)
	return token, nil
}

// CreateSession signs a user in and returns the cookie token.
func (db *DB) CreateSession(userID string) (string, error) {
	return db.newSession(userID, "session", SessionTTL)
}

// NewInvite issues a one-time link for setting a password, replacing older ones.
func (db *DB) NewInvite(userID string) (string, error) {
	db.RevokeSessions(userID, "invite")
	return db.newSession(userID, "invite", InviteTTL)
}

func (db *DB) lookup(token, kind string) (*Session, *User, error) {
	if token == "" {
		return nil, nil, ErrNotFound
	}
	raw, err := db.s.get(tSessions, hashToken(token))
	if err != nil {
		return nil, nil, err
	}
	s, err := decodeAs[Session](raw)
	if err != nil || s.Kind != kind || time.Now().After(s.ExpiresAt) {
		return nil, nil, ErrNotFound
	}
	u, err := db.GetUser(s.UserID)
	if err != nil || u.Disabled {
		return nil, nil, ErrNotFound
	}
	return s, u, nil
}

// SessionUser returns the signed-in user for a cookie token.
func (db *DB) SessionUser(token string) (*User, error) {
	_, u, err := db.lookup(token, "session")
	return u, err
}

// EndSession signs out one session.
func (db *DB) EndSession(token string) {
	if token != "" {
		_ = db.s.del(tSessions, hashToken(token))
	}
}

// RevokeSessions removes a user's sessions of one kind ("" = all kinds).
func (db *DB) RevokeSessions(userID, kind string) {
	rows, err := db.s.list(tSessions, query{UserID: userID})
	if err != nil {
		return
	}
	for _, s := range decodeAll[Session](rows) {
		if kind == "" || s.Kind == kind {
			_ = db.s.del(tSessions, s.ID)
		}
	}
}

// InviteUser returns the account an invite link belongs to.
func (db *DB) InviteUser(token string) (*User, error) {
	_, u, err := db.lookup(token, "invite")
	if err != nil {
		return nil, ErrInvalidLink
	}
	return u, nil
}

// AcceptInvite sets the password from an invite link and consumes it.
func (db *DB) AcceptInvite(token, password string) (*User, error) {
	s, u, err := db.lookup(token, "invite")
	if err != nil {
		return nil, ErrInvalidLink
	}
	if err := db.SetPassword(u.ID, password); err != nil {
		return nil, err
	}
	_ = db.s.del(tSessions, s.ID)
	return db.GetUser(u.ID)
}
