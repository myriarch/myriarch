// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package authz

import (
	"slices"
	"testing"

	"github.com/myriarch/myriarch/internal/domain"
)

// fleets:set_version (select or clear the UI target version of a fleet) is an
// fleet_operator permission (and above); viewers and auditors only read.
func TestFleetVersionSetPermission(t *testing.T) {
	for role, want := range map[domain.Role]bool{domain.RoleViewer: false, domain.RoleAuditor: false, domain.RoleFleetOperator: true, domain.RoleOperator: true, domain.RoleAdmin: true, "": false} {
		if got := RoleHas(role, PermFleetVersionSet); got != want {
			t.Errorf("role %q: fleets:set_version = %v, want %v", role, got, want)
		}
	}
	if PermFleetVersionSet != "fleets:set_version" {
		t.Errorf("permission name: %q", PermFleetVersionSet)
	}
	operator := &Principal{Type: PrincipalUser, ID: "u", Role: domain.RoleOperator}
	viewer := &Principal{Type: PrincipalToken, ID: "t", Role: domain.RoleViewer}
	if !operator.Can(PermFleetVersionSet) || viewer.Can(PermFleetVersionSet) {
		t.Error("principals follow their role")
	}
	if !System.Can(PermFleetVersionSet) {
		t.Error("the system principal may do everything")
	}
	// every role keeps the permissions it had: the new one is only added
	for _, p := range []Permission{PermRead, PermAgentsOperate, PermRolloutsOperate, PermAuditRead} {
		if !RoleHas(domain.RoleOperator, p) {
			t.Errorf("operator lost %s", p)
		}
	}
}

func permSet(r domain.Role) []Permission {
	p := PermissionsFor(r)
	slices.Sort(p)
	return p
}

// Each role includes the one before it and adds at least one permission.
func TestRolesFormAChain(t *testing.T) {
	roles := domain.Roles()
	for i := 1; i < len(roles); i++ {
		lower, higher := PermissionsFor(roles[i-1]), PermissionsFor(roles[i])
		for _, p := range lower {
			if !RoleHas(roles[i], p) {
				t.Errorf("%s lacks %s of %s", roles[i], p, roles[i-1])
			}
		}
		if len(higher) <= len(lower) {
			t.Errorf("%s adds nothing to %s", roles[i], roles[i-1])
		}
		if !roles[i].AtLeast(roles[i-1]) || roles[i-1].AtLeast(roles[i]) {
			t.Errorf("rank of %s and %s", roles[i-1], roles[i])
		}
	}
}

func TestExactPermissionSetsOfTheMiddleRoles(t *testing.T) {
	want := map[domain.Role][]Permission{
		domain.RoleAuditor: {PermRead, PermSavedFilters, PermAuditRead},
		domain.RoleFleetOperator: {PermRead, PermSavedFilters, PermAuditRead, PermAgentsOperate, PermRolloutsOperate,
			PermFleetVersionSet, PermReleasesAcknowledge},
		domain.RoleOperator: {PermRead, PermSavedFilters, PermAuditRead, PermAgentsOperate, PermRolloutsOperate,
			PermFleetVersionSet, PermReleasesAcknowledge, PermAgentsDelete, PermGitOpsSync, PermArtifactsManage, PermNotificationsTest},
	}
	for role, perms := range want {
		slices.Sort(perms)
		if got := permSet(role); !slices.Equal(got, perms) {
			t.Errorf("%s: got %v, want %v", role, got, perms)
		}
	}
	for _, p := range []Permission{PermTokensManage, PermEnrollmentManage, PermUsersManage} {
		if RoleHas(domain.RoleOperator, p) || !RoleHas(domain.RoleAdmin, p) {
			t.Errorf("%s belongs to admin only", p)
		}
	}
}

func TestUnknownRoleHasNoPermissions(t *testing.T) {
	for _, r := range []domain.Role{"", "root", "Auditor", "fleet-operator"} {
		if got := PermissionsFor(r); got == nil || len(got) != 0 {
			t.Errorf("role %q: %v", r, got)
		}
		if (&Principal{Type: PrincipalUser, Role: r}).Can(PermRead) {
			t.Errorf("role %q can read", r)
		}
	}
}
