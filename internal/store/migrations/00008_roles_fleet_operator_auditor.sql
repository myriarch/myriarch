-- Copyright The Myriarch Authors
-- SPDX-License-Identifier: Apache-2.0

-- The built-in roles "auditor" and "fleet_operator" (ADR-0055): two roles between viewer and operator. A user or an API
-- token can carry them from now on.
--
-- The check constraints of users.role and api_tokens.role list the roles. The new roles are stored by the new binary
-- only. A replica of the previous version gives a role that it does not know no permissions, so a row with a new role
-- fails closed there (docs/security/model.md, "Roles").
--
-- Rolling update: expand only. The replicas of the previous version keep working on the wider constraints.
-- Compatibility level: unchanged. The level of the schema stays where it was.

-- +goose Up

ALTER TABLE users DROP CONSTRAINT users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('viewer', 'auditor', 'fleet_operator', 'operator', 'admin'));
ALTER TABLE api_tokens DROP CONSTRAINT api_tokens_role_check;
ALTER TABLE api_tokens ADD CONSTRAINT api_tokens_role_check CHECK (role IN ('viewer', 'auditor', 'fleet_operator', 'operator', 'admin'));

-- +goose Down

UPDATE users SET role = 'viewer' WHERE role IN ('auditor', 'fleet_operator');
UPDATE api_tokens SET role = 'viewer' WHERE role IN ('auditor', 'fleet_operator');
ALTER TABLE users DROP CONSTRAINT users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('viewer', 'operator', 'admin'));
ALTER TABLE api_tokens DROP CONSTRAINT api_tokens_role_check;
ALTER TABLE api_tokens ADD CONSTRAINT api_tokens_role_check CHECK (role IN ('viewer', 'operator', 'admin'));
