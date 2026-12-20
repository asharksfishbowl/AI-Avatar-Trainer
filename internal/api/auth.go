package api

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/learning"
)

const sessionCookie = "session"

func (s *Server) registerAuth() {
	m := s.Mux
	m.HandleFunc("GET /v1/auth/me", s.handleMe)
	m.HandleFunc("POST /v1/auth/setup", s.handleSetup)
	m.HandleFunc("POST /v1/auth/login", s.handleLogin)
	m.HandleFunc("POST /v1/auth/logout", s.handleLogout)
	m.HandleFunc("POST /v1/auth/password", s.handleChangePassword)
	m.HandleFunc("GET /v1/auth/invite/{token}", s.handleGetInvite)
	m.HandleFunc("POST /v1/auth/invite/{token}", s.handleAcceptInvite)

	m.HandleFunc("GET /v1/me/enrollments", s.handleMyEnrollments)
	m.HandleFunc("GET /v1/orgs/{org}/users", s.handleListUsers)
	m.HandleFunc("POST /v1/orgs/{org}/users", s.handleCreateUser)
	m.HandleFunc("PUT /v1/users/{id}", s.handleUpdateUser)
	m.HandleFunc("POST /v1/users/{id}/invite", s.handleReinvite)
}

// Handler wraps the mux with cross-site request protection.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if !sameOrigin(r) {
				writeErr(w, http.StatusForbidden, "cross-site request blocked")
				return
			}
			// HTML forms can only send these types; our UI always sends JSON or nothing.
			ct := strings.ToLower(r.Header.Get("Content-Type"))
			if strings.HasPrefix(ct, "application/x-www-form-urlencoded") ||
				strings.HasPrefix(ct, "multipart/form-data") || strings.HasPrefix(ct, "text/plain") {
				writeErr(w, http.StatusUnsupportedMediaType, "send JSON")
				return
			}
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		s.Mux.ServeHTTP(w, r)
	})
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		ref := r.Header.Get("Referer")
		if ref == "" {
			return true // non-browser clients
		}
		origin = ref
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

// ---- session helpers ----

func (s *Server) currentUser(r *http.Request) *learning.User {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return nil
	}
	u, err := s.Learning.SessionUser(c.Value)
	if err != nil {
		return nil
	}
	return u
}

func secureRequest(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u *learning.User) bool {
	token, err := s.Learning.CreateSession(u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not sign in")
		return false
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		Secure: secureRequest(r), SameSite: http.SameSiteLaxMode,
		MaxAge: int(learning.SessionTTL.Seconds()),
	})
	return true
}

// requireUser returns the signed-in user or writes 401.
func (s *Server) requireUser(w http.ResponseWriter, r *http.Request) (*learning.User, bool) {
	u := s.currentUser(r)
	if u == nil {
		writeErr(w, http.StatusUnauthorized, "please sign in")
		return nil, false
	}
	return u, true
}

// hasOrgRole reports whether u may act in orgID with one of roles (none = any member).
func hasOrgRole(u *learning.User, orgID string, roles ...string) bool {
	if u == nil {
		return false
	}
	if u.Role == learning.RoleSuperadmin {
		return true
	}
	if u.OrgID != orgID {
		return false
	}
	if len(roles) == 0 {
		return true
	}
	for _, role := range roles {
		if u.Role == role {
			return true
		}
	}
	return false
}

// requireOrg checks sign-in and org membership/role. Outsiders get 404 so org
// ids can't be probed.
func (s *Server) requireOrg(w http.ResponseWriter, r *http.Request, orgID string, roles ...string) (*learning.User, bool) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return nil, false
	}
	if !hasOrgRole(u, orgID) {
		writeErr(w, http.StatusNotFound, "not found")
		return nil, false
	}
	if !hasOrgRole(u, orgID, roles...) {
		writeErr(w, http.StatusForbidden, "you don't have permission to do that")
		return nil, false
	}
	return u, true
}

// superadminOnly guards the developer/integration routes that mint avatar sessions.
func (s *Server) superadminOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := s.requireUser(w, r)
		if !ok {
			return
		}
		if u.Role != learning.RoleSuperadmin {
			writeErr(w, http.StatusForbidden, "platform administrators only")
			return
		}
		h(w, r)
	}
}

// ---- login rate limiting ----

type limiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
}

const (
	loginWindow   = 15 * time.Minute
	loginMaxFails = 8
)

func (l *limiter) blocked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cut := time.Now().Add(-loginWindow)
	kept := l.failures[key][:0]
	for _, t := range l.failures[key] {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	l.failures[key] = kept
	return len(kept) >= loginMaxFails
}

func (l *limiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.failures) > 10000 {
		l.failures = map[string][]time.Time{}
	}
	l.failures[key] = append(l.failures[key], time.Now())
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, key)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ---- handlers ----

func (s *Server) mePayload(u *learning.User) map[string]any {
	out := map[string]any{"user": u.View()}
	if u.OrgID != "" {
		if org, err := s.Learning.GetOrg(u.OrgID); err == nil {
			out["org"] = org
		}
	}
	return out
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if u == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error":       "please sign in",
			"needs_setup": s.Learning.CountUsers() == 0,
		})
		return
	}
	writeJSON(w, http.StatusOK, s.mePayload(u))
}

// handleSetup creates the first platform administrator. It only works while
// there are no accounts at all.
func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	if s.Learning.CountUsers() > 0 {
		writeErr(w, http.StatusConflict, "setup is already complete — sign in instead")
		return
	}
	var body struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decode(w, r, &body) {
		return
	}
	u, _, err := s.Learning.CreateUser(learning.User{Name: body.Name, Email: body.Email, Role: learning.RoleSuperadmin}, body.Password)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.startSession(w, r, u) {
		writeJSON(w, http.StatusCreated, s.mePayload(u))
	}
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decode(w, r, &body) {
		return
	}
	key := clientIP(r) + "|" + strings.ToLower(strings.TrimSpace(body.Email))
	if s.logins.blocked(key) || s.logins.blocked(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many attempts — wait 15 minutes and try again")
		return
	}
	u, err := s.Learning.Authenticate(body.Email, body.Password)
	if err != nil {
		s.logins.fail(key)
		s.logins.fail(clientIP(r))
		writeErr(w, http.StatusUnauthorized, err.Error())
		return
	}
	s.logins.reset(key)
	if s.startSession(w, r, u) {
		writeJSON(w, http.StatusOK, s.mePayload(u))
	}
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		s.Learning.EndSession(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !decode(w, r, &body) {
		return
	}
	if _, err := s.Learning.Authenticate(u.Email, body.Current); err != nil {
		writeErr(w, http.StatusBadRequest, "your current password is incorrect")
		return
	}
	if err := s.Learning.SetPassword(u.ID, body.New); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.startSession(w, r, u) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

func (s *Server) handleGetInvite(w http.ResponseWriter, r *http.Request) {
	u, err := s.Learning.InviteUser(r.PathValue("token"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	out := map[string]any{"name": u.Name, "email": u.Email}
	if org, err := s.Learning.GetOrg(u.OrgID); err == nil {
		out["org"] = map[string]any{"name": org.Name, "branding": org.Branding}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAcceptInvite(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if !decode(w, r, &body) {
		return
	}
	u, err := s.Learning.AcceptInvite(r.PathValue("token"), body.Password)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, learning.ErrInvalidLink) {
			status = http.StatusNotFound
		}
		writeErr(w, status, err.Error())
		return
	}
	if s.startSession(w, r, u) {
		writeJSON(w, http.StatusOK, s.mePayload(u))
	}
}

func (s *Server) handleMyEnrollments(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enrollments": s.Learning.UserEnrollments(u.ID)})
}

// ---- people ----

func views(users []*learning.User) []learning.UserView {
	out := make([]learning.UserView, 0, len(users))
	for _, u := range users {
		out = append(out, u.View())
	}
	return out
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("org")
	if _, ok := s.requireOrg(w, r, orgID, learning.RoleAdmin); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": views(s.Learning.ListUsers(orgID))})
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("org")
	if _, ok := s.requireOrg(w, r, orgID, learning.RoleAdmin); !ok {
		return
	}
	if _, err := s.Learning.GetOrg(orgID); err != nil {
		writeErr(w, http.StatusNotFound, "organization not found")
		return
	}
	var body struct {
		Name       string `json:"name"`
		Email      string `json:"email"`
		EmployeeID string `json:"employee_id"`
		Role       string `json:"role"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Role == "" {
		body.Role = learning.RoleLearner
	}
	if body.Role == learning.RoleSuperadmin {
		writeErr(w, http.StatusBadRequest, "platform administrators can't be created here")
		return
	}
	u, invite, err := s.Learning.CreateUser(learning.User{
		OrgID: orgID, Name: body.Name, Email: body.Email, EmployeeID: body.EmployeeID, Role: body.Role,
	}, "")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": u.View(), "invite_token": invite})
}

// loadManagedUser fetches a user the caller administers.
func (s *Server) loadManagedUser(w http.ResponseWriter, r *http.Request) (*learning.User, *learning.User, bool) {
	me, ok := s.requireUser(w, r)
	if !ok {
		return nil, nil, false
	}
	target, err := s.Learning.GetUser(r.PathValue("id"))
	if err != nil || (target.Role == learning.RoleSuperadmin && me.Role != learning.RoleSuperadmin) || !hasOrgRole(me, target.OrgID) {
		writeErr(w, http.StatusNotFound, "user not found")
		return nil, nil, false
	}
	if !hasOrgRole(me, target.OrgID, learning.RoleAdmin) {
		writeErr(w, http.StatusForbidden, "you don't have permission to do that")
		return nil, nil, false
	}
	return me, target, true
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	me, target, ok := s.loadManagedUser(w, r)
	if !ok {
		return
	}
	var body struct {
		Name       *string `json:"name"`
		EmployeeID *string `json:"employee_id"`
		Role       *string `json:"role"`
		Disabled   *bool   `json:"disabled"`
	}
	if !decode(w, r, &body) {
		return
	}
	if target.ID == me.ID && ((body.Disabled != nil && *body.Disabled) || (body.Role != nil && *body.Role != me.Role)) {
		writeErr(w, http.StatusBadRequest, "you can't disable your own account or change your own role")
		return
	}
	if body.Role != nil && (!learning.ValidRole(*body.Role) || (*body.Role == learning.RoleSuperadmin) != (target.Role == learning.RoleSuperadmin)) {
		writeErr(w, http.StatusBadRequest, "invalid role")
		return
	}
	updated, err := s.Learning.UpdateUser(target.ID, func(u *learning.User) error {
		if body.Name != nil && strings.TrimSpace(*body.Name) != "" {
			u.Name = strings.TrimSpace(*body.Name)
		}
		if body.EmployeeID != nil {
			u.EmployeeID = strings.TrimSpace(*body.EmployeeID)
		}
		if body.Role != nil {
			u.Role = *body.Role
		}
		if body.Disabled != nil {
			u.Disabled = *body.Disabled
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if updated.Disabled {
		s.Learning.RevokeSessions(updated.ID, "")
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": updated.View()})
}

// handleReinvite issues a fresh set-password link (also used as a password reset).
func (s *Server) handleReinvite(w http.ResponseWriter, r *http.Request) {
	_, target, ok := s.loadManagedUser(w, r)
	if !ok {
		return
	}
	invite, err := s.Learning.NewInvite(target.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": target.View(), "invite_token": invite})
}
