// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myriarch/myriarch/internal/config"
	"github.com/myriarch/myriarch/internal/domain"
	"github.com/myriarch/myriarch/internal/eventbus"
	"github.com/myriarch/myriarch/internal/eventbus/pgbus"
	"github.com/myriarch/myriarch/internal/leader/pglock"
	"github.com/myriarch/myriarch/internal/pgsession"
	"github.com/myriarch/myriarch/internal/store"
	"github.com/myriarch/myriarch/internal/store/postgres"
	"github.com/myriarch/myriarch/internal/testutil/pgtest"
)

// publicRelations returns the number of relations (tables, indexes, sequences) in the schema public and how many of them
// belong to another role than the one of the session.
func publicRelations(t *testing.T, pool *pgxpool.Pool) (total, foreign int) {
	t.Helper()
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT count(*),
       count(*) FILTER (WHERE c.relowner <> (SELECT oid FROM pg_roles WHERE rolname = current_user))
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public'`).Scan(&total, &foreign))
	return total, foreign
}

// leaderLockHolder returns the backend that holds the session advisory lock key in the database of pool, 0 for none.
func leaderLockHolder(t *testing.T, pool *pgxpool.Pool, key int64) int32 {
	t.Helper()
	var pid int32
	err := pool.QueryRow(context.Background(), `SELECT l.pid FROM pg_locks l
WHERE l.locktype = 'advisory' AND l.granted AND l.objsubid = 1
  AND l.database = (SELECT oid FROM pg_database WHERE datname = current_database())
  AND l.classid = (($1::bigint >> 32) & 4294967295)::bigint::oid
  AND l.objid = ($1::bigint & 4294967295)::bigint::oid`, key).Scan(&pid)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0
	}
	require.NoError(t, err)
	return pid
}

// The usual setup of a managed PostgreSQL service or of a database administrator: the server connects as a role that owns its
// database and has no other attribute (pgtest.OwnerRoleAttributes) and no membership in another role. The migrations from an
// empty database, the store operations of the start and of the leader jobs, the event bus (LISTEN/NOTIFY) and the leader lock
// (a session advisory lock, and the end of a lock session of the same role, which pglock asks for when its leader cannot
// confirm the session) need nothing beyond the ownership of the database. PostgreSQL 15 and later give the owner of a database
// the schema public through the role pg_database_owner.
func TestServerNeedsOnlyTheOwnershipOfItsDatabase(t *testing.T) {
	owned := pgtest.NewOwnedDatabase(t)
	ctx := ctxT(t)
	cfg := config.Default().Database
	cfg.DSN = owned.DSN
	pool, err := postgres.Connect(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	// The session is the role, the role owns the database and has nothing else.
	var user, database, owner string
	var super, createDB, createRole, replication, bypassRLS bool
	var memberships int
	require.NoError(t, pool.QueryRow(ctx, `SELECT current_user, current_database(), pg_get_userbyid(d.datdba),
       r.rolsuper, r.rolcreatedb, r.rolcreaterole, r.rolreplication, r.rolbypassrls,
       (SELECT count(*) FROM pg_auth_members m WHERE m.member = r.oid)
FROM pg_roles r, pg_database d WHERE r.rolname = current_user AND d.datname = current_database()`).
		Scan(&user, &database, &owner, &super, &createDB, &createRole, &replication, &bypassRLS, &memberships))
	require.Equal(t, owned.Role, user)
	require.Equal(t, owned.Database, database)
	require.Equal(t, owned.Role, owner)
	require.False(t, super || createDB || createRole || replication || bypassRLS, "the role has an attribute beyond LOGIN")
	require.Zero(t, memberships, "the role is a member of another role")

	latest := latestMigration(t)
	template := pgtest.NewPool(t) // migrated by the admin role of the test server
	if !t.Run("migrations from an empty database", func(t *testing.T) {
		var logs lockedBuffer
		st, err := postgres.PrepareSchema(ctx, pool, true, testLogger(&logs))
		require.NoError(t, err)
		assert.Equal(t, latest, st.Version)
		assert.Equal(t, currentLevel(t, template), st.Level)
		assert.Equal(t, int(latest), strings.Count(logs.String(), "migration applied"))
		total, foreign := publicRelations(t, pool)
		templateTotal, _ := publicRelations(t, template)
		assert.Equal(t, templateTotal, total, "the role creates the relations that the admin role created in the template")
		assert.Zero(t, foreign, "every relation of the schema belongs to the role")

		// the next start, with or without database.migrateOnStart, finds nothing to do
		var second lockedBuffer
		again, err := postgres.PrepareSchema(ctx, pool, false, testLogger(&second))
		require.NoError(t, err)
		assert.Equal(t, st, again)
		assert.Empty(t, second.String())
	}) {
		return
	}

	db := postgres.New(pool, nil)
	rolloutID := uuid.Nil
	if !t.Run("store operations of the start and of the leader jobs", func(t *testing.T) {
		// The start: the bootstrap admin (an upsert, then its row locked in a transaction), the key of the download tokens and
		// the row of the replica.
		users, err := db.Identity().ListUsers(ctx)
		require.NoError(t, err)
		assert.Empty(t, users)
		u, err := db.Identity().UpsertUser(ctx, domain.User{ID: uuid.New(), Subject: "bootstrap:admin", Provider: domain.ProviderBootstrap,
			Name: "admin", Role: domain.RoleAdmin, RoleSource: "mapping"})
		require.NoError(t, err)
		require.NoError(t, db.InTx(ctx, func(tx store.Store) error {
			_, err := tx.Identity().LockUser(ctx, u.ID)
			return err
		}))
		created, err := db.KV().PutIfAbsent(ctx, "auth/download-secret", bytes.Repeat([]byte{7}, 32))
		require.NoError(t, err)
		assert.True(t, created)
		require.NoError(t, db.Replicas().Heartbeat(ctx, domain.Replica{ID: "replica-a", Hostname: "server-a.example.com", Version: "test", StartedAt: time.Now()}))

		// The leader jobs: a GitOps snapshot (LOCK TABLE), a rollout with more targets than the COPY threshold (COPY FROM
		// STDIN), an audit entry, and the retention delete and the config GC (SET LOCAL statement_timeout).
		_, err = db.GitOps().ApplySnapshot(ctx, testSnapshot("c1", 1, nil),
			domain.GitOpsSync{Trigger: "startup", StartedAt: time.Now(), Result: "applied", Commit: &domain.GitCommit{SHA: "c1"}})
		require.NoError(t, err)
		r := newRollout(domain.RolloutKindVersion, domain.RolloutPending, 2)
		require.NoError(t, db.Rollouts().Create(ctx, r, targetsFor(1100, 2, "0.163.0")))
		got, err := db.Rollouts().Get(ctx, r.ID)
		require.NoError(t, err)
		assert.Equal(t, 1100, got.Counts.Total)
		rolloutID = r.ID
		require.NoError(t, db.Audit().Append(ctx, domain.AuditEvent{ActorType: domain.ActorSystem, ActorID: "system", Action: "rollout.start", Result: "success"}))
		_, err = db.Audit().DeleteBefore(ctx, time.Now().Add(-time.Hour))
		require.NoError(t, err)
		_, err = db.Configs().GC(ctx, time.Now().Add(-time.Hour))
		require.NoError(t, err)
		_, version, err := db.SchemaInfo(ctx)
		require.NoError(t, err)
		assert.Equal(t, latest, version)
	}) {
		return
	}

	t.Run("event bus", func(t *testing.T) {
		var logs lockedBuffer
		bus, err := pgbus.New(ctx, pool, "replica-a", testLogger(&logs), nil)
		require.NoError(t, err)
		defer func() { _ = bus.Close() }()
		events, unsubscribe := bus.Subscribe(eventbus.RolloutChanged)
		defer unsubscribe()
		require.NoError(t, bus.Publish(ctx, eventbus.RolloutChanged,
			eventbus.RolloutChangedPayload{RolloutID: rolloutID, FleetName: "edge-nl", Status: domain.RolloutRunning}))
		select {
		case ev := <-events:
			assert.Equal(t, eventbus.RolloutChanged, ev.Type)
			assert.Equal(t, "replica-a", ev.Origin)
		case <-time.After(10 * time.Second):
			t.Fatal("the notification did not arrive")
		}
	})

	t.Run("leader lock", func(t *testing.T) {
		key := config.Default().HA.LeaderLockKey
		var logs lockedBuffer
		el := pglock.New(pool, key, "replica-a", testLogger(&logs), nil, pglock.WithSessionTimeout(pgsession.MinTimeout))
		elected := make(chan struct{}, 4)
		runCtx, stop := context.WithCancel(context.Background())
		stopped := make(chan struct{})
		go func() {
			defer close(stopped)
			_ = el.Run(runCtx, func(lctx context.Context) {
				elected <- struct{}{}
				<-lctx.Done()
			})
		}()
		defer func() { stop(); <-stopped }()
		waitElected := func(msg string) {
			t.Helper()
			select {
			case <-elected:
			case <-time.After(20 * time.Second):
				t.Fatal(msg)
			}
		}
		waitElected("the role does not get the leader lock")
		holder := leaderLockHolder(t, pool, key)
		require.NotZero(t, holder)

		// End the lock session over a regular connection of the same role, as pglock does when its leader cannot confirm the
		// session any more: a role may end the sessions of the same role without pg_signal_backend.
		var ended bool
		require.NoError(t, pool.QueryRow(ctx, `SELECT pg_terminate_backend($1)`, holder).Scan(&ended))
		require.True(t, ended)
		waitElected("the elector does not take the lock again after its session ended")
		assert.True(t, el.IsLeader())
		assert.NotEqual(t, holder, leaderLockHolder(t, pool, key))
		// the role can read pg_locks and pg_database, which the elector's statements use; its own statement found the session
		// already ended here (the direct call above ended it), so it ran without an error and without a row
		assert.NotContains(t, logs.String(), "could not end the lock session")
	})
}
