-- Copyright The Myriarch Authors
-- SPDX-License-Identifier: Apache-2.0

-- The one retry after a supervisor restart during an apply (docs/design/opamp-server.md, "Supervisor restart during an
-- apply"): restart_retry_config_hash is the desired hash for which the server used its single retry. A supervisor of
-- 0.166.0 or newer reports the apply that a restart interrupted as FAILED; the server offers the hash once more and
-- marks it failed only when the same hash is interrupted a second time. The value is cleared when the desired hash
-- changes and by an operator's retry or resync. No query of the desired state reads it.
--
-- An older replica neither sets nor clears the column. A value that it leaves in place denies at most the one retry,
-- which is the behaviour of the previous version.
--
-- Rolling update: expand only. Older replicas ignore the new column.
-- Compatibility level: unchanged.

-- +goose Up

ALTER TABLE agents ADD COLUMN restart_retry_config_hash bytea;

-- +goose Down

ALTER TABLE agents DROP COLUMN restart_retry_config_hash;
