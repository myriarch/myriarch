// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package pgtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"testing"

	"github.com/jackc/pgx/v5"
)

// OwnerRoleAttributes are the attributes of the role of NewOwnedDatabase: it
// can log in and has no other attribute. That is the role that a managed
// PostgreSQL service or a database administrator typically gives an
// application, together with the ownership of its database.
const OwnerRoleAttributes = "LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS"

// errNoSuperuser is returned by Server.NewOwnedDatabase when the admin role
// cannot create a role and a database that this role owns.
var errNoSuperuser = errors.New("the role of the server is not a superuser: it cannot create a role and a database that the role owns")

// OwnedDatabase is an empty database that a role of its own owns.
type OwnedDatabase struct {
	// Database is the name of the database.
	Database string
	// Role is the name of the role that owns the database. It has
	// OwnerRoleAttributes, no membership in another role and no privilege
	// outside its database.
	Role string
	// DSN connects as Role to Database. It holds the password of the role:
	// never log it.
	DSN string
}

// NewOwnedDatabase creates a role with OwnerRoleAttributes and a random
// password, and an empty database (with the collation of PGTEST_COLLATION)
// that the role owns. The cleanup func drops the database and the role. The
// admin role must be a superuser, which the user of the embedded server always
// is; otherwise the error is errNoSuperuser.
func (s *Server) NewOwnedDatabase(ctx context.Context) (OwnedDatabase, func(), error) {
	super, err := s.adminIsSuperuser(ctx)
	if err != nil {
		return OwnedDatabase{}, nil, err
	}
	if !super {
		return OwnedDatabase{}, nil, errNoSuperuser
	}
	coll, err := collationClause()
	if err != nil {
		return OwnedDatabase{}, nil, err
	}
	secret := make([]byte, 16)
	if _, err := rand.Read(secret); err != nil {
		return OwnedDatabase{}, nil, err
	}
	password := hex.EncodeToString(secret) // hex: the literal below needs no escaping (DDL takes no parameters)
	name := s.databaseName("o")
	role := name + "_owner"
	roleID, dbID := pgx.Identifier{role}.Sanitize(), pgx.Identifier{name}.Sanitize()
	if err := s.adminExec(ctx, "CREATE ROLE "+roleID+" "+OwnerRoleAttributes+" PASSWORD '"+password+"'"); err != nil {
		return OwnedDatabase{}, nil, fmt.Errorf("create role %s: %w", role, err)
	}
	dropRole := func() { _ = s.adminExec(context.Background(), "DROP ROLE IF EXISTS "+roleID) }
	if err := s.createDatabase(ctx, "CREATE DATABASE "+dbID+" OWNER "+roleID+" "+coll, name); err != nil {
		dropRole()
		return OwnedDatabase{}, nil, err
	}
	return OwnedDatabase{Database: name, Role: role, DSN: s.dsnAs(name, role, password)}, func() {
		s.dropDatabase(context.Background(), name) // first the database: a role that owns one cannot be dropped
		dropRole()
	}, nil
}

// adminIsSuperuser reports whether the admin role of the server is a
// superuser.
func (s *Server) adminIsSuperuser(ctx context.Context) (bool, error) {
	conn, err := s.adminConnect(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Close(ctx)
	var super bool
	err = conn.QueryRow(ctx, `SELECT rolsuper FROM pg_roles WHERE rolname = current_user`).Scan(&super)
	return super, err
}

// dsnAs returns the DSN of database db (see DSN) with the user and password of
// another role. A URL gets them as its user information, without user and
// password parameters that would override it; a keyword/value string gets the
// two keywords appended, since the last value of a keyword wins.
func (s *Server) dsnAs(db, user, password string) string {
	dsn := s.DSN(db)
	if u, err := url.Parse(dsn); err == nil && (u.Scheme == "postgres" || u.Scheme == "postgresql") {
		u.User = url.UserPassword(user, password)
		if q := u.Query(); q.Has("user") || q.Has("password") {
			q.Del("user")
			q.Del("password")
			u.RawQuery = q.Encode()
		}
		return u.String()
	}
	return dsn + " user=" + quoteKV(user) + " password=" + quoteKV(password)
}

// NewOwnedDatabase returns an empty database that a role of its own owns (see
// Server.NewOwnedDatabase). The database and the role are dropped when the test
// ends. Requires RunWithMigratedTemplate in TestMain; otherwise the test is
// skipped, and also when the role of PGTEST_DSN is not a superuser.
func NewOwnedDatabase(t testing.TB) OwnedDatabase {
	t.Helper()
	srv := Shared()
	if srv == nil {
		t.Skip("pgtest: no server (use pgtest.RunWithMigratedTemplate in TestMain, or PGTEST_SKIP is set)")
	}
	db, cleanup, err := srv.NewOwnedDatabase(context.Background())
	if errors.Is(err, errNoSuperuser) {
		t.Skipf("pgtest: %v", err)
	}
	if err != nil {
		t.Fatalf("pgtest: owned database: %v", err)
	}
	t.Cleanup(cleanup)
	return db
}
