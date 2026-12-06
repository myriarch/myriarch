// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

import { screen } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { getDb } from '@/mocks/db';
import { server } from '@/mocks/server';
import { renderApp } from '@/test/utils';

function emptyServer(gitops: boolean) {
  const system = getDb().system();
  server.use(
    http.get('/api/v1/fleets', () => HttpResponse.json({ items: [] })),
    http.get('/api/v1/system/info', () =>
      HttpResponse.json({ ...system, features: { ...system.features, gitops } }),
    ),
  );
}

describe('empty Fleets page', () => {
  it('sends the person to Git first when GitOps is off', async () => {
    emptyServer(false);
    renderApp({ route: '/fleets' });
    expect(await screen.findByText(/GitOps is off on this server/)).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Connect Git' }).getAttribute('href')).toBe('/gitops');
  });

  it('points to the repository when Git is connected', async () => {
    emptyServer(true);
    renderApp({ route: '/fleets' });
    expect(await screen.findByText(/maintained as YAML in the GitOps repository/)).toBeTruthy();
    expect(screen.queryByText(/GitOps is off on this server/)).toBeNull();
  });
});
