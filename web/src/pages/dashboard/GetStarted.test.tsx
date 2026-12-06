// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { afterEach, describe, expect, it } from 'vitest';
import { getDb } from '@/mocks/db';
import { server } from '@/mocks/server';
import { renderApp } from '@/test/utils';

afterEach(() => {
  localStorage.clear();
});

/** A server that has just been installed: no Git, no fleet, no host. */
function emptyServer() {
  const stats = getDb().overview();
  server.use(
    http.get('/api/v1/stats/overview', () =>
      HttpResponse.json({
        ...stats,
        agents: { ...stats.agents, total: 0, online: 0, offline: 0 },
        gitops: { state: 'never', issueCount: 0 },
      }),
    ),
    http.get('/api/v1/fleets', () => HttpResponse.json({ items: [] })),
  );
}

const step = (id: string) => screen.findByTestId(`get-started-${id}`);

describe('Get started card', () => {
  it('shows every step as open on an empty server', async () => {
    emptyServer();
    renderApp({ route: '/' });
    for (const id of ['connectGit', 'fleet', 'addHost']) {
      const el = await step(id);
      expect(within(el).getByLabelText('Open')).toBeTruthy();
    }
    // The session did not come from the one-time token.
    expect(screen.queryByTestId('get-started-keepAccess')).toBeNull();
  });

  it('announces the state of a step', async () => {
    emptyServer();
    renderApp({ route: '/' });
    expect(within(await step('fleet')).getByRole('img', { name: 'Open' })).toBeTruthy();
  });

  it('opens the Connect repository dialog from the first step', async () => {
    emptyServer();
    renderApp({ route: '/' });
    const user = userEvent.setup();
    await user.click(
      within(await step('connectGit')).getByRole('button', { name: 'Connect repository' }),
    );
    expect(await screen.findByRole('dialog', { name: 'Connect a Git repository' })).toBeTruthy();
  });

  it('marks the steps that are done', async () => {
    const stats = getDb().overview();
    emptyServer();
    server.use(
      http.get('/api/v1/stats/overview', () =>
        HttpResponse.json({
          ...stats,
          agents: { ...stats.agents, total: 0 },
          gitops: { state: 'ok', issueCount: 0 },
        }),
      ),
    );
    renderApp({ route: '/' });
    expect(within(await step('connectGit')).getByLabelText('Done')).toBeTruthy();
    expect(within(await step('fleet')).getByLabelText('Open')).toBeTruthy();
  });

  it('is gone when every step is done', async () => {
    renderApp({ route: '/' });
    await screen.findByText('Total agents');
    expect(screen.queryByTestId('get-started')).toBeNull();
  });

  it('shows Keep access after a sign-in with the one-time token and no other login', async () => {
    emptyServer();
    const db = getDb();
    db.sessionAuthMethod = 'bootstrap';
    db.authConfig.bootstrapPasswordEnabled = false;
    db.authConfig.oidcEnabled = false;
    renderApp({ route: '/' });
    const el = await step('keepAccess');
    expect(el.textContent).toContain('myriarchd auth hash-password');
    expect(el.textContent).toContain('auth.bootstrapAdmin.passwordHashFile');
    expect(el.textContent).toMatch(/single sign-on/i);
  });

  it('hides Keep access when a bootstrap password or OIDC exists', async () => {
    emptyServer();
    const db = getDb();
    db.sessionAuthMethod = 'bootstrap';
    db.authConfig.bootstrapPasswordEnabled = true;
    renderApp({ route: '/' });
    await step('connectGit');
    expect(screen.queryByTestId('get-started-keepAccess')).toBeNull();
  });

  it('opens the Add host dialog from the last step', async () => {
    emptyServer();
    renderApp({ route: '/' });
    const user = userEvent.setup();
    await user.click(within(await step('addHost')).getByRole('button', { name: 'Add host' }));
    expect(await screen.findByRole('dialog', { name: 'Add host' })).toBeTruthy();
  });

  it('can be dismissed, and stays dismissed', async () => {
    emptyServer();
    const { unmount } = renderApp({ route: '/' });
    const user = userEvent.setup();
    await step('fleet');
    await user.click(screen.getByRole('button', { name: 'Dismiss' }));
    await waitFor(() => expect(screen.queryByTestId('get-started')).toBeNull());
    unmount();
    renderApp({ route: '/' });
    await screen.findByText('Total agents');
    expect(screen.queryByTestId('get-started')).toBeNull();
  });

  it('is not shown to a viewer', async () => {
    emptyServer();
    renderApp({ route: '/', role: 'viewer' });
    await screen.findByText('Total agents');
    expect(screen.queryByTestId('get-started')).toBeNull();
  });
});
