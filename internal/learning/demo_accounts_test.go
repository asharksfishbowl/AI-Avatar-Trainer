package learning

import "testing"

func TestSeedTestAccounts(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := SeedTestAccounts(db, "blue", "light"); err != nil {
		t.Fatal(err)
	}
	if err := SeedTestAccounts(db, "blue", "light"); err != nil {
		t.Fatalf("second seed should be idempotent: %v", err)
	}
	for _, a := range DemoAccounts() {
		u, err := db.Authenticate(a.Email, a.Password)
		if err != nil {
			t.Fatalf("login %s: %v", a.Email, err)
		}
		if u.Role != a.Role {
			t.Fatalf("%s role = %s, want %s", a.Email, u.Role, a.Role)
		}
		if a.Role != RoleSuperadmin && u.OrgID != "demo" {
			t.Fatalf("%s org = %s", a.Email, u.OrgID)
		}
	}
	if n := db.CountUsers(); n != len(DemoAccounts()) {
		t.Fatalf("users = %d, want %d", n, len(DemoAccounts()))
	}
}
