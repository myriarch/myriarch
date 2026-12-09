// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package configload

import (
	"strings"
	"testing"

	"github.com/myriarch/myriarch/internal/config"
	"github.com/myriarch/myriarch/internal/domain"
)

func oidcMod(f func(o *config.OIDCConfig)) error {
	c := prodConfig()
	f(&c.Auth.OIDC)
	return Validate(&c, false)
}

func TestDefaultRoleNamesTheFiveRoles(t *testing.T) {
	err := oidcMod(func(o *config.OIDCConfig) { o.DefaultRole = "fleet-operator" })
	msg := problemMap(err)["auth.oidc.defaultRole"]
	for _, r := range []string{"viewer", "auditor", "fleet_operator", "operator", "admin"} {
		if !strings.Contains(msg, r) {
			t.Errorf("the message does not name %q: %q", r, msg)
		}
	}
	if !strings.Contains(msg, "fleet-operator") {
		t.Errorf("the message must name the refused value: %q", msg)
	}
	for _, r := range domain.Roles() {
		if err := oidcMod(func(o *config.OIDCConfig) { o.DefaultRole = r }); problemMap(err)["auth.oidc.defaultRole"] != "" {
			t.Errorf("defaultRole %s: %v", r, err)
		}
	}
}

func TestRoleMappingAcceptsTheNewKeys(t *testing.T) {
	nobody := func(o *config.OIDCConfig) { o.RoleMapping = config.RoleMapping{} }
	for name, f := range map[string]func(o *config.OIDCConfig){
		"group auditor":        func(o *config.OIDCConfig) { o.RoleMapping.Auditor = []string{"audit-team"} },
		"group fleetOperator":  func(o *config.OIDCConfig) { o.RoleMapping.FleetOperator = []string{"fleet-team"} },
		"user auditor":         func(o *config.OIDCConfig) { o.RoleMapping.Users.Auditor = []string{"sub:abc"} },
		"user fleetOperator":   func(o *config.OIDCConfig) { o.RoleMapping.Users.FleetOperator = []string{"email:una@example.test"} },
		"user fleetOperator 2": func(o *config.OIDCConfig) { o.RoleMapping.Users.FleetOperator = []string{"sub:a", "sub:b"} },
	} {
		// a mapping that has only the new keys is not empty
		if err := oidcMod(func(o *config.OIDCConfig) { nobody(o); f(o) }); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if pm := problemMap(oidcMod(nobody)); pm["auth.oidc.roleMapping"] == "" {
		t.Errorf("an empty mapping without a default role must still fail: %v", pm)
	}
}

func TestMalformedUserEntriesOfTheNewRolesNameTheirPath(t *testing.T) {
	err := oidcMod(func(o *config.OIDCConfig) {
		o.RoleMapping.Users.FleetOperator = []string{"sub:ok", "root"}
		o.RoleMapping.Users.Auditor = []string{"email:nobody"}
	})
	pm := problemMap(err)
	const want = `must be "sub:<subject>" or "email:<address>"`
	if pm["auth.oidc.roleMapping.users.fleetOperator[1]"] != want {
		t.Errorf("fleetOperator: %v", Problems(err))
	}
	if pm["auth.oidc.roleMapping.users.auditor[0]"] != want {
		t.Errorf("auditor: %v", Problems(err))
	}
	if pm["auth.oidc.roleMapping.users.fleetOperator[0]"] != "" {
		t.Errorf("a valid entry must not be reported: %v", Problems(err))
	}
}

func TestRoleMappingKeysLoadFromTheFileAndStayStrict(t *testing.T) {
	good := strings.Replace(prodMinimal, "      admin: [admins]\n",
		"      admin: [admins]\n      fleetOperator: [fleet-team]\n      auditor: [audit-team]\n      users:\n        fleetOperator: [\"sub:u1\"]\n        auditor: [\"sub:u2\"]\n", 1)
	cfg, err := load(writeFile(t, "c.yaml", good), false, env(nil))
	if err != nil {
		t.Fatal(err)
	}
	rm := cfg.Auth.OIDC.RoleMapping
	if len(rm.FleetOperator) != 1 || len(rm.Auditor) != 1 || len(rm.Users.FleetOperator) != 1 || len(rm.Users.Auditor) != 1 {
		t.Errorf("mapping: %+v", rm)
	}
	// an unknown key below roleMapping stays an error
	bad := strings.Replace(prodMinimal, "      admin: [admins]\n", "      admin: [admins]\n      fleetoperator: [x]\n", 1)
	if _, err := load(writeFile(t, "c2.yaml", bad), false, env(nil)); err == nil {
		t.Error("an unknown key below roleMapping must be refused")
	}
}

// The new group lists drive the provider hints like the old ones.
func TestGroupMappingUsedCountsTheNewLists(t *testing.T) {
	for name, rm := range map[string]config.RoleMapping{
		"fleetOperator": {FleetOperator: []string{"x"}},
		"auditor":       {Auditor: []string{"x"}},
	} {
		if !groupMappingUsed(rm) {
			t.Errorf("%s: groups are mapped", name)
		}
	}
	if groupMappingUsed(config.RoleMapping{Users: config.UserRoleMapping{Auditor: []string{"sub:x"}}}) {
		t.Error("user entries are no group mapping")
	}
}
