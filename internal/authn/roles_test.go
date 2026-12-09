// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package authn_test

import (
	"testing"

	"github.com/myriarch/myriarch/internal/authn"
	"github.com/myriarch/myriarch/internal/config"
	"github.com/myriarch/myriarch/internal/domain"
)

// The role of a sign-in is the highest role of the mappings (admin, operator, fleetOperator, auditor, viewer), else the
// default role.
func TestOIDCResolvesTheFiveRoles(t *testing.T) {
	groupsOf := func(rm config.RoleMapping) func(o *config.OIDCConfig) {
		return func(o *config.OIDCConfig) { o.RoleMapping = rm }
	}
	cases := []struct {
		name   string
		mutate func(o *config.OIDCConfig)
		groups []string
		want   domain.Role // "" = access denied
	}{
		{"auditor group", groupsOf(config.RoleMapping{Auditor: []string{"audit-team"}}), []string{"audit-team"}, domain.RoleAuditor},
		{"fleet operator group", groupsOf(config.RoleMapping{FleetOperator: []string{"fleet-team"}}), []string{"fleet-team"}, domain.RoleFleetOperator},
		{"auditor user entry", groupsOf(config.RoleMapping{Users: config.UserRoleMapping{Auditor: []string{"sub:user-1"}}}), nil, domain.RoleAuditor},
		{"fleet operator user entry", groupsOf(config.RoleMapping{Users: config.UserRoleMapping{FleetOperator: []string{"sub:user-1"}}}), nil, domain.RoleFleetOperator},
		{"fleet operator over auditor", groupsOf(config.RoleMapping{Auditor: []string{"a"}, FleetOperator: []string{"f"}}), []string{"a", "f"}, domain.RoleFleetOperator},
		{"fleet operator over auditor in the user mapping", groupsOf(config.RoleMapping{Users: config.UserRoleMapping{
			Auditor: []string{"sub:user-1"}, FleetOperator: []string{"sub:user-1"}}}), nil, domain.RoleFleetOperator},
		{"operator over fleet operator", groupsOf(config.RoleMapping{Operator: []string{"o"}, FleetOperator: []string{"f"}}), []string{"f", "o"}, domain.RoleOperator},
		{"fleet operator group, operator user entry", groupsOf(config.RoleMapping{FleetOperator: []string{"f"},
			Users: config.UserRoleMapping{Operator: []string{"sub:user-1"}}}), []string{"f"}, domain.RoleOperator},
		{"auditor over viewer", groupsOf(config.RoleMapping{Viewer: []string{"v"}, Auditor: []string{"a"}}), []string{"v", "a"}, domain.RoleAuditor},
		{"admin over everything", groupsOf(config.RoleMapping{Admin: []string{"x"}, Operator: []string{"o"}, FleetOperator: []string{"f"},
			Auditor: []string{"a"}, Viewer: []string{"v"}}), []string{"v", "a", "f", "o", "x"}, domain.RoleAdmin},
		{"no match and no default role", groupsOf(config.RoleMapping{Auditor: []string{"a"}}), []string{"other"}, ""},
		{"default role auditor", func(o *config.OIDCConfig) { o.RoleMapping = config.RoleMapping{}; o.DefaultRole = domain.RoleAuditor }, nil, domain.RoleAuditor},
		{"default role fleet_operator", func(o *config.OIDCConfig) {
			o.RoleMapping = config.RoleMapping{}
			o.DefaultRole = domain.RoleFleetOperator
		}, nil, domain.RoleFleetOperator},
		{"a mapped role beats the default role", func(o *config.OIDCConfig) {
			o.RoleMapping = config.RoleMapping{FleetOperator: []string{"f"}}
			o.DefaultRole = domain.RoleAuditor
		}, []string{"f"}, domain.RoleFleetOperator},
		{"an unknown default role grants nothing", func(o *config.OIDCConfig) { o.RoleMapping = config.RoleMapping{}; o.DefaultRole = "fleet-operator" }, nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			idp := newIdP(t)
			e := neutralEnv(t, idp, c.mutate)
			r, cl := signInWith(t, e, idp, map[string]any{"groups": c.groups})
			if c.want == "" {
				if r.Header.Get("Location") != "/login?error=access_denied" || cl.cookie(authn.SessionCookie) != "" {
					t.Fatalf("must be denied: %d %s", r.Code, r.Header.Get("Location"))
				}
				return
			}
			if r.Code != 302 || r.Header.Get("Location") != "/" {
				t.Fatalf("%d %s", r.Code, r.Header.Get("Location"))
			}
			if me := meOf(t, cl); me.Role != c.want {
				t.Fatalf("role %s, want %s", me.Role, c.want)
			}
		})
	}
}

// Tokens shaped like those of Microsoft Entra ID: app roles in the "roles" claim.
func TestOIDCEntraTokensWithTheNewRoles(t *testing.T) {
	withNewRoles := func(o *config.OIDCConfig) {
		o.RoleMapping.FleetOperator = []string{"myriarch.fleet-operator"}
		o.RoleMapping.Auditor = []string{"myriarch.auditor"}
	}
	t.Run("app roles of the new roles", func(t *testing.T) {
		for name, tc := range map[string]struct {
			roles []string
			want  domain.Role
		}{
			"auditor":                     {[]string{"myriarch.auditor"}, domain.RoleAuditor},
			"fleet operator":              {[]string{"myriarch.fleet-operator"}, domain.RoleFleetOperator},
			"auditor and viewer":          {[]string{"myriarch.viewer", "myriarch.auditor"}, domain.RoleAuditor},
			"fleet operator and auditor":  {[]string{"myriarch.auditor", "myriarch.fleet-operator"}, domain.RoleFleetOperator},
			"fleet operator and operator": {[]string{"myriarch.fleet-operator", "myriarch.operator"}, domain.RoleOperator},
			"fleet operator and admin":    {[]string{"myriarch.admin", "myriarch.fleet-operator"}, domain.RoleAdmin},
		} {
			t.Run(name, func(t *testing.T) {
				idp := newIdP(t)
				e := newEnv(t, envOpts{auth: entraAuth(idp, withNewRoles), httpCli: idp.srv.Client()})
				_, cl := signInWith(t, e, idp, map[string]any{"sub": "u1", "roles": tc.roles})
				if me := meOf(t, cl); me.Role != tc.want {
					t.Fatalf("role %s, want %s", me.Role, tc.want)
				}
			})
		}
	})

	overage := func(sub string) map[string]any {
		// what Entra sends for a user in more than 200 groups and without an app role: a pointer to the Graph API
		return map[string]any{"sub": sub,
			"_claim_names":   map[string]any{"groups": "src1"},
			"_claim_sources": map[string]any{"src1": map[string]any{"endpoint": "https://graph.windows.net/tenant/users/" + sub + "/getMemberObjects"}}}
	}
	t.Run("the overage marker without a roles claim gives the default role", func(t *testing.T) {
		idp := newIdP(t)
		e := newEnv(t, envOpts{httpCli: idp.srv.Client(), auth: entraAuth(idp, func(o *config.OIDCConfig) {
			withNewRoles(o)
			o.DefaultRole = domain.RoleAuditor
		})})
		_, cl := signInWith(t, e, idp, overage("u7"))
		if me := meOf(t, cl); me.Role != domain.RoleAuditor {
			t.Fatalf("role %s, want auditor", me.Role)
		}
	})
	t.Run("the overage marker without a roles claim and without a default role is denied", func(t *testing.T) {
		idp := newIdP(t)
		e := newEnv(t, envOpts{httpCli: idp.srv.Client(), auth: entraAuth(idp, withNewRoles)})
		r, cl := signInWith(t, e, idp, overage("u8"))
		if r.Header.Get("Location") != "/login?error=access_denied" || cl.cookie(authn.SessionCookie) != "" {
			t.Fatalf("must be denied: %d %s", r.Code, r.Header.Get("Location"))
		}
		if ev := e.findAudit("auth.login"); len(ev) != 1 || ev[0].Result != "failure" || ev[0].Details["reason"] != "no_role" {
			t.Fatalf("audit: %+v", ev)
		}
	})
	t.Run("an ID token of another tenant is refused by the issuer check", func(t *testing.T) {
		idp := newIdP(t)
		e := newEnv(t, envOpts{httpCli: idp.srv.Client(), auth: entraAuth(idp, withNewRoles)})
		// the signature and the audience are right; only the issuer path (the tenant) differs
		r, cl := signInWith(t, e, idp, map[string]any{"sub": "u9", "roles": []string{"myriarch.admin"},
			"iss": idp.srv.URL + "/6f1c2b1e-0000-4000-8000-000000000001/v2.0"})
		if r.Header.Get("Location") != "/login?error=oidc_error" || cl.cookie(authn.SessionCookie) != "" {
			t.Fatalf("must be refused: %d %s", r.Code, r.Header.Get("Location"))
		}
		if ev := e.findAudit("auth.login"); len(ev) != 1 || ev[0].Result != "failure" || ev[0].Details["reason"] != "id_token_invalid" {
			t.Fatalf("audit: %+v", ev)
		}
	})
}
