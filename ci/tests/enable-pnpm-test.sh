#!/usr/bin/env bash
# Copyright The Myriarch Authors
# SPDX-License-Identifier: Apache-2.0

# Tests the bounded retry of ci/enable-pnpm.sh with a stub corepack in front of PATH: a download that fails twice and then
# succeeds, one that always fails (a clear error after the last attempt), one that works at once, and the use of the directory.
#
#   ci/tests/enable-pnpm-test.sh          exit 0 = all cases as expected
set -uo pipefail
# shellcheck source=ci/tests/lib-test.sh
. "$(dirname "${BASH_SOURCE[0]}")/lib-test.sh"
cd "${ROOT}" || exit 1

W="${TEST_TMP}"
mkdir -p "${W}/bin" "${W}/pkg"
cat > "${W}/bin/corepack" <<'STUB'
#!/bin/sh
# Stub: "corepack enable" works; "corepack install" fails the first STUB_FAILS times, then works. Every call is logged.
echo "$* (in $(basename "$(pwd)"))" >> "${STUB_LOG}"
case "$1" in
  enable) exit 0 ;;
  install)
    n="$(cat "${STUB_COUNT}" 2>/dev/null || echo 0)"
    n=$((n + 1)); echo "${n}" > "${STUB_COUNT}"
    [ "${n}" -gt "${STUB_FAILS}" ] ;;
  *) exit 2 ;;
esac
STUB
chmod +x "${W}/bin/corepack"
export STUB_LOG="${W}/log" STUB_COUNT="${W}/count"

run() { # <fails> : runs the script with the stub and no real pauses
  : > "${STUB_LOG}"; rm -f "${STUB_COUNT}"
  STUB_FAILS="$1" PATH="${W}/bin:${PATH}" ENABLE_PNPM_PAUSES="0 0" sh ci/enable-pnpm.sh "${W}/pkg"
}
installs() { grep -c '^install' "${STUB_LOG}"; }

expect_ok "a download that works at once is tried once" run 0
[ "$(installs)" = 1 ] && ok "one attempt" || fail "one attempt (got $(installs))"
grep -q '^install (in pkg)' "${STUB_LOG}" && ok "the download runs in the package directory" || fail "the download runs in the package directory"
[ "$(head -n 1 "${STUB_LOG}" | cut -d' ' -f1)" = enable ] && ok "enable comes first" || fail "enable comes first"

expect_ok "a download that fails twice succeeds on the third attempt" run 2
[ "$(installs)" = 3 ] && ok "three attempts" || fail "three attempts (got $(installs))"

expect_fail "a download that always fails ends with a clear error" "after 3 attempts" run 99
[ "$(installs)" = 3 ] && ok "no attempt beyond the third" || fail "no attempt beyond the third (got $(installs))"

expect_fail "a missing directory argument is refused" "usage: ci/enable-pnpm.sh" env PATH="${W}/bin:${PATH}" sh ci/enable-pnpm.sh

finish_tests "enable-pnpm tests"
