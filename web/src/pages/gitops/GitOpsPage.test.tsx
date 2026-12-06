// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { ISSUE_REASONS } from '@/api/enums';
import type { Issue } from '@/api/types';
import i18n from '@/i18n';
import { getDb } from '@/mocks/db';
import { server } from '@/mocks/server';
import { renderApp } from '@/test/utils';

function system(patch: { gitops?: boolean; webhookSecret?: boolean; publicUrl?: string }) {
  const info = getDb().system();
  server.use(
    http.get('/api/v1/system/info', () =>
      HttpResponse.json({
        ...info,
        publicUrl: patch.publicUrl ?? info.publicUrl,
        features: { ...info.features, gitops: patch.gitops ?? true },
        settings: {
          ...info.settings,
          gitopsWebhookSecret: patch.webhookSecret ?? info.settings.gitopsWebhookSecret,
        },
      }),
    ),
  );
}

function failedStatus(issues: Issue[]) {
  const status = getDb().gitopsStatus;
  server.use(
    http.get('/api/v1/gitops/status', () =>
      HttpResponse.json({ ...status, state: 'error', issues }),
    ),
  );
}

describe('GitOps off', () => {
  it('shows an empty state with the dialog instead of Sync now', async () => {
    system({ gitops: false });
    renderApp({ route: '/gitops' });
    expect(await screen.findByText('GitOps is off on this server')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Sync now' })).toBeNull();
    const user = userEvent.setup();
    await user.click(screen.getByTestId('gitops-connect'));
    expect(await screen.findByRole('dialog', { name: 'Connect a Git repository' })).toBeTruthy();
  });
});

describe('GitOps on', () => {
  it('shows Sync now, the webhook URL and that a secret is set', async () => {
    system({ webhookSecret: true, publicUrl: 'https://myriarch.example.com/' });
    renderApp({ route: '/gitops' });
    expect(await screen.findByRole('button', { name: 'Sync now' })).toBeTruthy();
    const card = await screen.findByTestId('gitops-webhook');
    expect(card.textContent).toContain('https://myriarch.example.com/api/v1/gitops/webhook');
    expect(card.textContent).toContain('A webhook secret is set');
  });

  it('says that the webhook is off while no secret is set', async () => {
    system({ webhookSecret: false });
    renderApp({ route: '/gitops' });
    const card = await screen.findByTestId('gitops-webhook');
    expect(card.textContent).toContain('No webhook secret is set');
    expect(card.textContent).toContain('gitops.webhookSecretFile');
  });
});

describe('the next step of a sync problem', () => {
  const issue = (code: string, reason?: string): Issue => ({
    severity: 'error',
    code,
    message: `message of ${reason ?? code}`,
    ...(reason ? { reason: reason as Issue['reason'] } : {}),
  });

  it.each(ISSUE_REASONS)('names a next step for %s, in English and German', async (reason) => {
    failedStatus([issue('sync_failed', reason)]);
    for (const lang of ['en', 'de'] as const) {
      const { unmount } = renderApp({ route: '/gitops', lang });
      const row = await screen.findByTestId('issue-next');
      expect(row.textContent).toBe(i18n.getFixedT(lang)(`gitops.next.${reason}`));
      unmount();
    }
  });

  it('names a next step for path_not_found', async () => {
    failedStatus([issue('path_not_found')]);
    renderApp({ route: '/gitops' });
    const row = await screen.findByTestId('issue-next');
    expect(row.textContent).toContain('gitops.path');
  });

  it('adds nothing to other issues', async () => {
    failedStatus([issue('yaml_syntax')]);
    renderApp({ route: '/gitops' });
    await screen.findByText('message of yaml_syntax');
    expect(screen.queryByTestId('issue-next')).toBeNull();
    expect(within(document.body).queryAllByTestId('issue-next')).toHaveLength(0);
  });
});
