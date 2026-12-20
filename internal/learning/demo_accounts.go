package learning

import (
	"errors"
	"fmt"
)

// DemoAccount is a seeded sign-in used for trying each role.
type DemoAccount struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Role     string `json:"role"`
	OrgID    string `json:"org_id,omitempty"`
}

// DemoAccounts lists the built-in test accounts. Passwords are intentionally
// public: they exist only when SEED_TEST_ACCOUNTS is enabled.
func DemoAccounts() []DemoAccount {
	return []DemoAccount{
		{Name: "Demo Superadmin", Email: "superadmin@demo.local", Password: "DemoSuperadmin1", Role: RoleSuperadmin},
		{Name: "Demo Admin", Email: "admin@demo.local", Password: "DemoAdmin1234", Role: RoleAdmin, OrgID: "demo"},
		{Name: "Demo Manager", Email: "manager@demo.local", Password: "DemoManager12", Role: RoleManager, OrgID: "demo"},
		{Name: "Demo Learner", Email: "learner@demo.local", Password: "DemoLearner12", Role: RoleLearner, OrgID: "demo"},
	}
}

// SeedTestAccounts creates the demo organization (if needed) and one account
// per role. Existing emails are left unchanged so a restart never resets a
// password someone already used.
func SeedTestAccounts(db *DB, theme, mode string) error {
	if err := SeedDemo(db, theme, mode); err != nil {
		return err
	}
	orgID := "demo"
	if _, err := db.GetOrg(orgID); err != nil {
		orgs := db.ListOrgs()
		if len(orgs) == 0 {
			return fmt.Errorf("no organization available for test accounts")
		}
		orgID = orgs[0].ID
	}
	for _, a := range DemoAccounts() {
		org := a.OrgID
		if a.Role != RoleSuperadmin {
			org = orgID
		}
		_, _, err := db.CreateUser(User{
			OrgID: org,
			Name:  a.Name,
			Email: a.Email,
			Role:  a.Role,
		}, a.Password)
		if err != nil && !errors.Is(err, ErrEmailTaken) {
			return fmt.Errorf("seed %s: %w", a.Email, err)
		}
	}
	return nil
}
