// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package migrations_test

import (
	"context"
	"io/fs"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/myriarch/myriarch/internal/store/migrations"
	"github.com/myriarch/myriarch/internal/testutil/pgtest"
)

// TestAgentRestartRetryMigration checks the migration of agents.restart_retry_config_hash
// (expand only): a nullable bytea column, dropped again by Down.
func TestAgentRestartRetryMigration(t *testing.T) {
	pool := pgtest.NewPool(t)
	ctx := context.Background()

	column := func() (dataType, nullable string, found bool) {
		err := pool.QueryRow(ctx, `SELECT data_type, is_nullable FROM information_schema.columns
WHERE table_name = 'agents' AND column_name = 'restart_retry_config_hash'`).Scan(&dataType, &nullable)
		return dataType, nullable, err == nil
	}
	if dt, nl, ok := column(); !ok || dt != "bytea" || nl != "YES" {
		t.Fatalf("agents.restart_retry_config_hash: %q nullable=%q found=%v, want a nullable bytea column", dt, nl, ok)
	}
	var def *string
	if err := pool.QueryRow(ctx, `SELECT column_default FROM information_schema.columns
WHERE table_name = 'agents' AND column_name = 'restart_retry_config_hash'`).Scan(&def); err != nil || def != nil {
		t.Fatalf("the column has no default: %v %v", def, err)
	}

	// The version of the file depends on the order in which the branches of a
	// release are merged: find it by its name.
	files, err := fs.Glob(migrations.FS, "*_agent_restart_retry.sql")
	if err != nil || len(files) != 1 {
		t.Fatalf("migration file: %v %v", files, err)
	}
	version, err := strconv.ParseInt(strings.SplitN(files[0], "_", 2)[0], 10, 64)
	if err != nil {
		t.Fatal(err)
	}

	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, version-1); err != nil {
		t.Fatalf("down: %v", err)
	}
	if _, _, ok := column(); ok {
		t.Fatal("Down must drop the column")
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
	if _, _, ok := column(); !ok {
		t.Fatal("Up adds the column again")
	}
}
