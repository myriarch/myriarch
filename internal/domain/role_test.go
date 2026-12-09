// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import "testing"

func TestRolesAreOrderedAlongTheChain(t *testing.T) {
	want := []Role{RoleViewer, RoleAuditor, RoleFleetOperator, RoleOperator, RoleAdmin}
	got := Roles()
	if len(got) != len(want) {
		t.Fatalf("roles: %v", got)
	}
	for i, r := range want {
		if got[i] != r || !r.Valid() || RoleRank(r) != i+1 {
			t.Errorf("position %d: %q valid=%v rank=%d", i, got[i], r.Valid(), RoleRank(r))
		}
	}
}

func TestUnknownRolesAreInvalidAndRankZero(t *testing.T) {
	for _, r := range []Role{"", "root", "Admin", "fleet-operator"} {
		if r.Valid() || RoleRank(r) != 0 || r.AtLeast(RoleViewer) {
			t.Errorf("role %q: valid=%v rank=%d", r, r.Valid(), RoleRank(r))
		}
	}
	if RoleViewer.AtLeast("") {
		t.Error("nothing is at least an unknown role")
	}
}

func TestAtLeastFollowsTheChain(t *testing.T) {
	cases := []struct {
		r, other Role
		want     bool
	}{
		{RoleFleetOperator, RoleAuditor, true},
		{RoleFleetOperator, RoleOperator, false},
		{RoleAuditor, RoleViewer, true},
		{RoleViewer, RoleAuditor, false},
		{RoleAdmin, RoleFleetOperator, true},
	}
	for _, c := range cases {
		if got := c.r.AtLeast(c.other); got != c.want {
			t.Errorf("%s at least %s: %v", c.r, c.other, got)
		}
	}
}
