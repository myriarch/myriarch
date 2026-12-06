// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from 'vitest';
import { ApiError } from '@/api/errors';
import i18n from '@/i18n';
import { formatApiError } from './problem';

const t = i18n.getFixedT('en');
const tDe = i18n.getFixedT('de');

function error(code: ApiError['code'], status: number, reasons: string[] = []) {
  return new ApiError({
    status,
    code,
    message: 'x',
    problem: {
      type: 'about:blank',
      title: 'x',
      status,
      code: code as never,
      issues: reasons.map((r) => ({ severity: 'error' as const, code: r, message: r })),
    },
  });
}

describe('formatApiError next steps', () => {
  it.each(['no_fleet', 'fleet_ambiguous', 'fleet_mismatch', 'rollout_blocking'])(
    'names a next step for the placement reason %s, in both languages',
    (reason) => {
      const e = error('conflict', 409, [reason]);
      expect(formatApiError(t, e).next).toBeTruthy();
      expect(formatApiError(tDe, e).next).toBeTruthy();
      expect(formatApiError(t, e).next).not.toBe(formatApiError(tDe, e).next);
      // The title stays the one of the code.
      expect(formatApiError(t, e).title).toBe(t('errors.conflict'));
    },
  );

  it.each(['unauthorized', 'csrf_failed'] as const)('names a next step for %s', (code) => {
    expect(formatApiError(t, error(code, code === 'unauthorized' ? 401 : 403)).next).toBeTruthy();
  });

  it('keeps the title only for other codes', () => {
    const f = formatApiError(t, error('not_found', 404, ['something_else']));
    expect(f.next).toBeUndefined();
    expect(f.title).toBe(t('errors.not_found'));
    expect(formatApiError(t, new Error('boom')).next).toBeUndefined();
  });
});
