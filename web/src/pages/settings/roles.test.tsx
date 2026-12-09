// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { ROLES } from '@/api/enums';
import type { Permission, Role } from '@/api/types';
import { permissionsFor } from '@/mocks/db';
import { renderApp } from '@/test/utils';

const ROLLOUT_WAITING = '8a7d9c20-3b1e-4f65-b0a2-6c4e1d9f5a22';

describe('the five roles', () => {
  it('lists the roles in the order of the chain', () => {
    expect(ROLES).toEqual(['viewer', 'auditor', 'fleet_operator', 'operator', 'admin']);
  });

  it('gives the mock session the permissions of the server', () => {
    const viewer: Permission[] = ['read', 'saved_filters:write'];
    const auditor: Permission[] = [...viewer, 'audit:read'];
    const fleetOperator: Permission[] = [
      ...auditor,
      'agents:operate',
      'rollouts:operate',
      'fleets:set_version',
      'releases:acknowledge',
    ];
    const operator: Permission[] = [
      ...fleetOperator,
      'agents:delete',
      'gitops:sync',
      'artifacts:manage',
      'notifications:test',
    ];
    const admin: Permission[] = [...operator, 'tokens:manage', 'enrollment:manage', 'users:manage'];
    const want: Record<Role, Permission[]> = {
      viewer,
      auditor,
      fleet_operator: fleetOperator,
      operator,
      admin,
    };
    for (const role of ROLES) {
      expect([...permissionsFor(role)].sort()).toEqual([...want[role]].sort());
    }
    // each role includes the one before it and adds something
    for (let i = 1; i < ROLES.length; i++) {
      const lower = permissionsFor(ROLES[i - 1]!);
      const higher = permissionsFor(ROLES[i]!);
      expect(lower.every((p) => higher.includes(p))).toBe(true);
      expect(higher.length).toBeGreaterThan(lower.length);
    }
  });

  it('offers the five roles with their labels in the role select of the users', async () => {
    renderApp({ route: '/settings/users' });
    await screen.findAllByTestId('user-row');
    const select = screen
      .getAllByLabelText(/^Role: /)
      .find((el) => !(el as HTMLInputElement).disabled);
    expect(select).toBeTruthy();
    await userEvent.setup().click(select!);
    const list = document.getElementById(select!.getAttribute('aria-controls')!)!;
    const options = within(list)
      .getAllByRole('option', { hidden: true })
      .map((o) => o.textContent);
    expect(options).toEqual(['Viewer', 'Auditor', 'Fleet operator', 'Operator', 'Administrator']);
  });

  it('offers the five roles with their hints in the token form', async () => {
    renderApp({ route: '/settings/tokens' });
    const user = userEvent.setup();
    await user.click(await screen.findByRole('tab', { name: 'API tokens' }));
    await user.click((await screen.findAllByRole('button', { name: 'Create token' }))[0]!);
    await user.click(within(await screen.findByRole('dialog')).getByLabelText('Role'));
    const options = (await screen.findAllByRole('option', { hidden: true })).map(
      (o) => o.textContent,
    );
    expect(options).toEqual([
      'Viewer – Read only',
      'Auditor – Viewer plus the audit log',
      'Fleet operator – Auditor plus versions, rollouts and agent restarts',
      'Operator – Fleet operator plus GitOps sync, artifacts, test notifications and forgetting agents',
      'Administrator – Operator plus users and tokens',
    ]);
  });

  it('shows a fleet operator the rollout actions but not Sync now or the artifact actions', async () => {
    const view = renderApp({ route: `/rollouts/${ROLLOUT_WAITING}`, role: 'fleet_operator' });
    expect(await screen.findByTestId('approve-primary')).toBeTruthy();
    view.unmount();

    const gitops = renderApp({ route: '/gitops', role: 'fleet_operator' });
    await screen.findByText('Status');
    expect(screen.queryByRole('button', { name: 'Sync now' })).toBeNull();
    gitops.unmount();

    const artifacts = renderApp({ route: '/artifacts', role: 'fleet_operator' });
    await screen.findByRole('heading', { name: 'Artifacts' });
    expect(screen.queryByRole('button', { name: /Prefetch/ })).toBeNull();
    expect(screen.queryByRole('button', { name: /^Delete/ })).toBeNull();
    artifacts.unmount();

    renderApp({ route: '/gitops', role: 'operator' });
    expect(await screen.findByRole('button', { name: 'Sync now' })).toBeTruthy();
  });

  it('shows an auditor the audit log but no rollout action', async () => {
    const view = renderApp({ route: '/audit', role: 'auditor' });
    expect(await screen.findByRole('heading', { name: 'Audit log' })).toBeTruthy();
    expect(screen.queryByText('No permission')).toBeNull();
    view.unmount();

    renderApp({ route: `/rollouts/${ROLLOUT_WAITING}`, role: 'auditor' });
    await screen.findByText('Waves');
    expect(screen.queryByTestId('approve-primary')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Pause' })).toBeNull();
    expect(screen.getByText(/Actions require the fleet operator role/)).toBeTruthy();
  });
});
