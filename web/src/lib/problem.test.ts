// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from 'vitest';
import { ApiError } from '@/api/errors';
import i18n from '@/i18n';
import { ISSUE_REASONS } from '@/api/enums';
import { formatApiError, issueNextKey } from './problem';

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

describe('issueNextKey', () => {
  const issue = (code: string, reason?: string) =>
    ({ severity: 'error', code, message: 'x', reason }) as never;

  it.each(ISSUE_REASONS)('has a next step for the fetch reason %s, in both languages', (reason) => {
    const key = issueNextKey(issue('sync_failed', reason))!;
    expect(key).toBe(`gitops.next.${reason}`);
    expect(t(key)).not.toBe(key);
    expect(tDe(key)).not.toBe(key);
    expect(t(key)).not.toBe(tDe(key));
  });

  it('has a next step for path_not_found and none for other issues', () => {
    expect(issueNextKey(issue('path_not_found'))).toBe('gitops.next.path_not_found');
    expect(t('gitops.next.path_not_found')).not.toBe('gitops.next.path_not_found');
    expect(tDe('gitops.next.path_not_found')).not.toBe('gitops.next.path_not_found');
    expect(issueNextKey(issue('sync_failed'))).toBeUndefined();
    expect(issueNextKey(issue('yaml_syntax'))).toBeUndefined();
  });
});
