// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/myriarch/myriarch/internal/api"
	"github.com/myriarch/myriarch/internal/artifact"
	"github.com/myriarch/myriarch/internal/authn"
	"github.com/myriarch/myriarch/internal/authz"
	"github.com/myriarch/myriarch/internal/config"
	"github.com/myriarch/myriarch/internal/coreapi"
	"github.com/myriarch/myriarch/internal/domain"
	"github.com/myriarch/myriarch/internal/eventbus"
	"github.com/myriarch/myriarch/internal/fleetapi"
	"github.com/myriarch/myriarch/internal/gitops"
	"github.com/myriarch/myriarch/internal/httpserver"
	"github.com/myriarch/myriarch/internal/live"
)

// roleMatrixOps returns the operations of api/openapi.yaml that name a permission (not public or custom): operationId,
// method, path and permission.
func roleMatrixOps(t *testing.T) []struct{ id, method, path, perm string } {
	t.Helper()
	raw, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]yaml.Node `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	var ops []struct{ id, method, path, perm string }
	for path, item := range spec.Paths {
		for method, node := range item {
			switch method {
			case "get", "post", "put", "patch", "delete":
			default:
				continue
			}
			var op struct {
				OperationID string `yaml:"operationId"`
				Permission  string `yaml:"x-permission"`
			}
			if err := node.Decode(&op); err != nil {
				t.Fatalf("%s %s: %v", method, path, err)
			}
			if op.Permission == "" || op.Permission == "public" || op.Permission == "custom" {
				continue
			}
			ops = append(ops, struct{ id, method, path, perm string }{op.OperationID, strings.ToUpper(method), path, op.Permission})
		}
	}
	sort.Slice(ops, func(i, j int) bool { return ops[i].id < ops[j].id })
	return ops
}

// TestRoleMatrixOverEveryOperation sends, for every operation with a permission and for every role of the chain, an
// authenticated request with a valid CSRF token through the real route table. The answer is 403 with the detail
// `permission "<p>" is required (role "<r>")` exactly when authz.RoleHas(role, p) is false, and anything else otherwise
// (a handler may refuse for its own reasons, so the detail is compared, not only the status). The permission of the route
// is the one that the contract names, and the roles of the chain only ever add permissions.
func TestRoleMatrixOverEveryOperation(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	st := routesStore{kv: &routesKV{m: map[string][]byte{}}}
	authSvc, err := authn.New(context.Background(), config.AuthConfig{SessionTTL: time.Hour}, config.ServerConfig{}, config.OpAMPConfig{},
		authn.Deps{Store: st, Logger: quiet})
	if err != nil {
		t.Fatal(err)
	}
	hub := live.New(eventbus.NewMemory("x", 0), nil, quiet)
	modules := []api.Module{authSvc.Module(), hub.Module()}
	modules = append(modules, coreapi.New(coreapi.Deps{Logger: quiet})...)
	syncer, err := gitops.NewSyncer(config.GitOpsConfig{}, gitops.Deps{Logger: quiet})
	if err != nil {
		t.Fatal(err)
	}
	artifacts, err := artifact.NewCache(config.ArtifactsConfig{Dir: t.TempDir()}, artifact.Deps{Logger: quiet})
	if err != nil {
		t.Fatal(err)
	}
	modules = append(modules, fleetapi.New(fleetapi.Deps{Logger: quiet, Syncer: syncer, Artifacts: artifacts})...)

	routes := map[string]api.Route{}
	for _, m := range modules {
		for _, r := range m.Routes() {
			routes[r.OperationID] = r
		}
	}

	ops := roleMatrixOps(t)
	if len(ops) < 50 {
		t.Fatalf("suspiciously few operations with a permission: %d", len(ops))
	}
	roles := domain.Roles()
	requests := 0
	for _, role := range roles {
		srv, err := httpserver.New(config.ServerConfig{}, httpserver.Deps{Auth: csrfAuth{role: role}, Modules: modules, Logger: quiet})
		if err != nil {
			t.Fatal(err)
		}
		for _, op := range ops {
			if got := string(routes[op.id].Permission); got != op.perm {
				t.Errorf("%s: the route requires %q, the contract says %q", op.id, got, op.perm)
				continue
			}
			path := "/api/v1" + op.path
			for strings.Contains(path, "{") {
				i, j := strings.Index(path, "{"), strings.Index(path, "}")
				value := "x"
				if path[i+1:j] == "version" {
					value = "0.162.0"
				}
				path = path[:i] + value + path[j+1:]
			}
			var body io.Reader
			if op.method != http.MethodGet && op.method != http.MethodDelete {
				body = strings.NewReader(`{}`)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond) // a stream ends with the request
			req := httptest.NewRequest(op.method, path, body).WithContext(ctx)
			req.Header.Set("Cookie", "s=1")
			req.Header.Set("X-CSRF-Token", "good")
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			func() {
				defer cancel()
				defer func() { _ = recover() }() // a handler without its backing store may panic after the permission check
				srv.Handler().ServeHTTP(rec, req)
			}()
			requests++

			wantDenied := !authz.RoleHas(role, authz.Permission(op.perm))
			denied := fmt.Sprintf("permission %q is required (role %q)", op.perm, role)
			var problem api.Problem
			_ = json.Unmarshal(rec.Body.Bytes(), &problem)
			isDenied := rec.Code == http.StatusForbidden && problem.Detail == denied
			switch {
			case wantDenied && !isDenied:
				t.Errorf("%s (%s %s) as %s: %d %s, want 403 %q", op.id, op.method, op.path, role, rec.Code, strings.TrimSpace(rec.Body.String()), denied)
			case !wantDenied && rec.Code == http.StatusForbidden && strings.Contains(rec.Body.String(), "permission "):
				t.Errorf("%s (%s %s) as %s: refused for the permission %q, which the role has", op.id, op.method, op.path, role, op.perm)
			case !wantDenied && rec.Code == http.StatusUnauthorized:
				t.Errorf("%s as %s: 401 for an authenticated request", op.id, role)
			}
		}
	}
	if want := len(ops) * len(roles); requests != want {
		t.Fatalf("%d requests, want %d", requests, want)
	}
	t.Logf("route matrix: %d operations x %d roles = %d requests", len(ops), len(roles), requests)

	// the named operations of the roles
	has := func(role domain.Role, opID string) bool {
		for _, op := range ops {
			if op.id == opID {
				return authz.RoleHas(role, authz.Permission(op.perm))
			}
		}
		t.Fatalf("operation %s is not in the contract", opID)
		return false
	}
	for _, id := range []string{"selectFleetVersion", "pauseRollout", "restartAgent", "acknowledgeRelease"} {
		if !has(domain.RoleFleetOperator, id) || has(domain.RoleAuditor, id) {
			t.Errorf("%s: a fleet_operator may call it, an auditor may not", id)
		}
	}
	for _, id := range []string{"triggerGitOpsSync", "prefetchArtifacts", "deleteArtifact", "deleteAgent", "testNotificationChannel",
		"createApiToken", "updateUser", "createEnrollmentToken"} {
		if has(domain.RoleFleetOperator, id) {
			t.Errorf("%s: a fleet_operator must get 403", id)
		}
	}
	if !has(domain.RoleAuditor, "listAuditEvents") || has(domain.RoleViewer, "listAuditEvents") {
		t.Error("listAuditEvents: an auditor reads the audit log, a viewer does not")
	}
}
