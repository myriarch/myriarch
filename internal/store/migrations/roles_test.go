// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package migrations_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/myriarch/myriarch/internal/domain"
	"github.com/myriarch/myriarch/internal/store/migrations"
	"github.com/myriarch/myriarch/internal/testutil/pgtest"
)

// TestRolesMigration checks 00008 (expand only): users and API tokens store each of the five roles and nothing else, and
// Down maps the two new roles to viewer before it restores the three-role checks.
func TestRolesMigration(t *testing.T) {
	pool := pgtest.NewPool(t)
	ctx := context.Background()

	// the constraints keep the names that the Down section relies on
	for _, name := range []string{"users_role_check", "api_tokens_role_check"} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_constraint WHERE conname = $1 AND contype = 'c'`, name).Scan(&n); err != nil || n != 1 {
			t.Fatalf("constraint %s: %d %v", name, n, err)
		}
	}

	user := `INSERT INTO users (id, subject, provider, role) VALUES ($1, $2, 'oidc', $3)`
	tok := `INSERT INTO api_tokens (id, name, display_prefix, hash, role, created_by) VALUES ($1, $2, 'myra_', $3, $4, 'user')`
	for i, r := range domain.Roles() {
		id := "00000000-0000-7000-8000-00000000d00" + string(rune('1'+i))
		if _, err := pool.Exec(ctx, user, id, "sub-"+string(r), string(r)); err != nil {
			t.Fatalf("user with role %s: %v", r, err)
		}
		tid := "00000000-0000-7000-8000-00000000e00" + string(rune('1'+i))
		if _, err := pool.Exec(ctx, tok, tid, "tok-"+string(r), []byte("h"+string(r)), string(r)); err != nil {
			t.Fatalf("token with role %s: %v", r, err)
		}
		var got string
		if err := pool.QueryRow(ctx, `SELECT role FROM users WHERE id = $1`, id).Scan(&got); err != nil || got != string(r) {
			t.Fatalf("user role read back: %q %v", got, err)
		}
	}
	if _, err := pool.Exec(ctx, user, "00000000-0000-7000-8000-00000000d0ff", "sub-x", "fleet-operator"); err == nil {
		t.Fatal("an unknown role must be refused for a user")
	}
	if _, err := pool.Exec(ctx, tok, "00000000-0000-7000-8000-00000000e0ff", "tok-x", []byte("hx"), "root"); err == nil {
		t.Fatal("an unknown role must be refused for an API token")
	}

	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, 7); err != nil {
		t.Fatalf("down: %v", err)
	}
	for _, table := range []string{"users", "api_tokens"} {
		rows, err := pool.Query(ctx, `SELECT role, count(*) FROM `+table+` GROUP BY role`)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]int{}
		for rows.Next() {
			var r string
			var n int
			if err := rows.Scan(&r, &n); err != nil {
				t.Fatal(err)
			}
			got[r] = n
		}
		rows.Close()
		if got["viewer"] != 3 || got["operator"] != 1 || got["admin"] != 1 || len(got) != 3 {
			t.Fatalf("%s after Down: %v", table, got)
		}
	}
	if _, err := pool.Exec(ctx, user, "00000000-0000-7000-8000-00000000d0aa", "sub-again", "auditor"); err == nil {
		t.Fatal("after Down the role auditor must be refused again")
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
	if _, err := pool.Exec(ctx, user, "00000000-0000-7000-8000-00000000d0aa", "sub-again", "fleet_operator"); err != nil {
		t.Fatalf("role fleet_operator after Up again: %v", err)
	}
}
