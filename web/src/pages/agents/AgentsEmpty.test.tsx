// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

import { screen } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { getDb } from '@/mocks/db';
import { server } from '@/mocks/server';
import { renderApp } from '@/test/utils';

function emptyServer({ gitops, fleets }: { gitops: boolean; fleets: boolean }) {
  const system = getDb().system();
  server.use(
    http.get('/api/v1/agents', () =>
      HttpResponse.json({ items: [], total: 0, limit: 50, offset: 0 }),
    ),
    http.get('/api/v1/system/info', () =>
      HttpResponse.json({ ...system, features: { ...system.features, gitops } }),
    ),
    ...(fleets ? [] : [http.get('/api/v1/fleets', () => HttpResponse.json({ items: [] }))]),
  );
}

describe('empty Agents page', () => {
  it('sends the person to Git first when GitOps is off', async () => {
    emptyServer({ gitops: false, fleets: false });
    renderApp({ route: '/agents' });
    expect(await screen.findByText(/GitOps is off on this server/)).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Connect Git' }).getAttribute('href')).toBe('/gitops');
  });

  it('asks for a fleet when Git is connected and no fleet exists', async () => {
    emptyServer({ gitops: true, fleets: false });
    renderApp({ route: '/agents' });
    expect(await screen.findByText(/No fleet exists yet/)).toBeTruthy();
  });

  it('keeps the enrollment hint when there is a fleet', async () => {
    emptyServer({ gitops: true, fleets: true });
    renderApp({ route: '/agents' });
    expect(await screen.findByText(/supervisor connects with an enrollment token/)).toBeTruthy();
    expect(screen.queryByText(/No fleet exists yet/)).toBeNull();
  });
});
