// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { server } from '@/mocks/server';
import { renderApp } from '@/test/utils';
import githubMyriarchd from './testdata/github.myriarchd.yaml?raw';
import githubValues from './testdata/github.values.yaml?raw';
import gitlabValues from './testdata/gitlab.values.yaml?raw';
import secretCompose from './testdata/secret-compose.txt?raw';
import secretKubernetes from './testdata/secret-kubernetes.txt?raw';

async function openDialog() {
  renderApp({ route: '/gitops' });
  const user = userEvent.setup();
  await user.click(await screen.findByRole('button', { name: 'Connect repository' }));
  const dialog = await screen.findByRole('dialog', { name: 'Connect a Git repository' });
  return { user, dialog };
}

const text = (el: HTMLElement) => el.textContent ?? '';

describe('the dialog Connect a repository', () => {
  it('has no token field and generates Kubernetes and Compose output for GitHub', async () => {
    const { user, dialog } = await openDialog();
    expect(within(dialog).queryByLabelText(/^token/i)).toBeNull();
    // Without a URL there is no output.
    expect(within(dialog).queryByTestId('connect-output')).toBeNull();

    await user.type(
      within(dialog).getByLabelText('Repository URL'),
      'https://github.com/example/gitops.git',
    );
    const out = await within(dialog).findByTestId('connect-output');
    // The provider is known from the host: no question about the type of the server.
    expect(within(dialog).queryByLabelText('Type of Git server')).toBeNull();
    expect(text(out)).toContain(githubValues.trim());
    expect(text(out)).toContain(secretKubernetes.trim());
    expect(
      within(dialog)
        .getByRole('link', { name: /Open the page for the token/ })
        .getAttribute('href'),
    ).toBe('https://github.com/settings/personal-access-tokens/new');
    expect(text(dialog)).toMatch(/Contents read-only/);

    await user.click(within(dialog).getByRole('button', { name: 'Docker Compose' }));
    expect(text(within(dialog).getByTestId('connect-output'))).toContain(githubMyriarchd.trim());
    expect(text(within(dialog).getByTestId('connect-output'))).toContain(secretCompose.trim());
  });

  it('needs the deploy token user for GitLab and puts the path in the values', async () => {
    const { user, dialog } = await openDialog();
    await user.type(
      within(dialog).getByLabelText('Repository URL'),
      'https://gitlab.com/example/platform/gitops.git',
    );
    await user.clear(within(dialog).getByLabelText('Branch'));
    await user.type(within(dialog).getByLabelText('Branch'), 'release/1');
    await user.type(within(dialog).getByLabelText(/^Path/), 'config');
    expect(within(dialog).queryByTestId('connect-output')).toBeNull();
    await user.type(within(dialog).getByLabelText('Token user name'), 'gitlab+deploy-token-1');
    expect(text(await within(dialog).findByTestId('connect-output'))).toContain(
      gitlabValues.trim(),
    );
    expect(text(dialog)).toMatch(/read_repository/);
  });

  it('asks once for the type of an unknown host and shows its hints', async () => {
    const { user, dialog } = await openDialog();
    await user.type(
      within(dialog).getByLabelText('Repository URL'),
      'https://git.example.com/platform/gitops.git',
    );
    expect(within(dialog).queryByTestId('connect-output')).toBeNull();
    await user.click(within(dialog).getByLabelText('Type of Git server'));
    await user.click(
      await screen.findByRole('option', { name: 'GitHub Enterprise Server', hidden: true }),
    );
    expect(await within(dialog).findByTestId('connect-output')).toBeTruthy();
    expect(text(dialog)).toContain('outbound.allowedCidrs');
    expect(text(dialog)).toContain('gitops.auth.caFile');
    expect(text(dialog)).toContain('networkPolicy.egress.extraPorts');
    expect(
      within(dialog)
        .getByRole('link', { name: /Open the page for the token/ })
        .getAttribute('href'),
    ).toBe('https://git.example.com/settings/personal-access-tokens/new');
  });

  it('refuses http and clears a URL with credentials', async () => {
    const { user, dialog } = await openDialog();
    const url = within(dialog).getByLabelText('Repository URL') as HTMLInputElement;
    await user.type(url, 'http://github.com/example/gitops.git');
    expect(await within(dialog).findByText('Use an https:// address.')).toBeTruthy();
    expect(within(dialog).queryByTestId('connect-output')).toBeNull();

    await user.clear(url);
    await user.click(url);
    await user.paste('https://user:secret@github.com/example/gitops.git');
    expect(url.value).not.toContain('secret');
    expect(url.value).toBe('');
    expect(await within(dialog).findByText(/removed from the field/)).toBeTruthy();
    expect(within(dialog).queryByTestId('connect-output')).toBeNull();
  });

  it('sends no request, and keeps the fields out of the URL and the storage', async () => {
    const requests: string[] = [];
    server.events.on('request:start', ({ request }) => requests.push(request.url));
    const { user, dialog } = await openDialog();
    const before = requests.length;
    await user.type(
      within(dialog).getByLabelText('Repository URL'),
      'https://github.com/example/gitops.git',
    );
    await within(dialog).findByTestId('connect-output');
    await user.click(within(dialog).getByRole('button', { name: 'Docker Compose' }));
    server.events.removeAllListeners();

    expect(requests.slice(before)).toEqual([]);
    expect(window.location.href).not.toContain('github.com/example');
    for (const store of [localStorage, sessionStorage]) {
      const all = JSON.stringify(Object.entries(store));
      expect(all).not.toContain('github.com/example');
      expect(all).not.toContain('gitops.git');
    }
  });
});
