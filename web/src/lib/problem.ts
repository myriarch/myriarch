// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

import type { TFunction } from 'i18next';
import { isApiError } from '@/api/errors';
import type { Issue } from '@/api/types';

export interface FormattedError {
  /** Localized, code based headline (errors.<code>). */
  title: string;
  /** Server supplied detail text (English), if any. */
  detail?: string;
  /** Localized next step for the problems of a first run (errors.next.<code>), if there is one. */
  next?: string;
  issues: Issue[];
  requestId?: string;
  code: string;
  status: number;
}

/** The codes (reasons of an issue, or the code of the problem) that have a next step. */
const NEXT_STEP_CODES = [
  'no_fleet',
  'fleet_ambiguous',
  'fleet_mismatch',
  'rollout_blocking',
  'unauthorized',
  'csrf_failed',
] as const;

/** Maps an error to a localized message. `code` is the stable key into `errors.<code>`. */
export function formatApiError(t: TFunction, error: unknown): FormattedError {
  if (isApiError(error)) {
    const key = `errors.${error.code}`;
    const title = t(key, { defaultValue: t('errors.unknown') });
    const detail =
      error.problem?.detail && error.problem.detail !== title ? error.problem.detail : undefined;
    const nextCode = [...error.issues.map((i) => i.code), error.code].find((c) =>
      (NEXT_STEP_CODES as readonly string[]).includes(c),
    );
    return {
      title,
      detail,
      next: nextCode ? t(`errors.next.${nextCode}`) : undefined,
      issues: error.issues,
      requestId: error.requestId,
      code: error.code,
      status: error.status,
    };
  }
  return {
    title: t('errors.unknown'),
    detail: error instanceof Error ? error.message : undefined,
    issues: [],
    code: 'unknown',
    status: 0,
  };
}
