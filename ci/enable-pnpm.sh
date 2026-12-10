#!/bin/sh
# Copyright The Myriarch Authors
# SPDX-License-Identifier: Apache-2.0

# Enables pnpm through corepack and downloads the pnpm version that the "packageManager" field of <dir>/package.json pins.
# The download comes from the npm registry, and a short network failure there used to fail the whole job at the first pnpm call.
# Only that download is retried: 3 attempts with pauses of 5 s and 10 s (ENABLE_PNPM_PAUSES, a list of seconds, sets other
# pauses; the attempts are the pauses plus one). The last failure ends the script with a message that names the attempts.
#
#   ci/enable-pnpm.sh <dir>        <dir> holds the package.json with the packageManager field (web or website)
set -eu
dir="${1:?usage: ci/enable-pnpm.sh <dir>}"
pauses="${ENABLE_PNPM_PAUSES:-5 10}"

corepack enable

attempt=1
# shellcheck disable=SC2086  # the pauses are a list of numbers
for pause in ${pauses} ""; do
  if (cd "${dir}" && corepack install); then
    exit 0
  fi
  if [ -z "${pause}" ]; then break; fi
  echo "corepack could not download pnpm (attempt ${attempt}), next attempt in ${pause} s" >&2
  sleep "${pause}"
  attempt=$((attempt + 1))
done
echo "::error::corepack could not download the pnpm of ${dir}/package.json after ${attempt} attempts" >&2
exit 1
