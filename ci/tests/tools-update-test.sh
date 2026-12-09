#!/usr/bin/env bash
# Copyright The Myriarch Authors
# SPDX-License-Identifier: Apache-2.0

# Tests the version comparison of ci/tools/update.sh (ci/tools/semver.sh), which decides whether a raise in raised() is obsolete:
# a release ranks above its pre-releases and pseudo-versions, and a raise to a release is not skipped while the current version
# is only a pre-release of it. No network.
#
#   ci/tests/tools-update-test.sh          exit 0 = all cases as expected
set -uo pipefail
# shellcheck source=ci/tests/lib-test.sh
. "$(dirname "${BASH_SOURCE[0]}")/lib-test.sh"
cd "${ROOT}" || exit 1
need_cmd python3
# shellcheck source=ci/tools/semver.sh
. "${CI_DIR}/tools/semver.sh"

# raise_obsolete <current> <target>: the test that update.sh applies (the raise is skipped when the current version is >= the target)
raise_obsolete() { semver_ge "$1" "$2"; }
yes_() { local n="$1"; shift; if "$@"; then ok "${n}"; else fail "${n}"; fi; }
no_() { local n="$1"; shift; if "$@"; then fail "${n}"; else ok "${n}"; fi; }

PSEUDO=v1.2.3-0.20240701034025-d67f41855da4
no_  "current v1.2.3-rc.1, raise to v1.2.3: the raise runs" raise_obsolete v1.2.3-rc.1 v1.2.3
no_  "current a pseudo-version of v1.2.3, raise to v1.2.3: the raise runs" raise_obsolete "${PSEUDO}" v1.2.3
yes_ "current v1.2.3, raise to v1.2.3: obsolete" raise_obsolete v1.2.3 v1.2.3
yes_ "current v1.2.4, raise to v1.2.3: obsolete" raise_obsolete v1.2.4 v1.2.3
yes_ "current v1.5.4, raise to a pseudo-version of v1.5.4: obsolete" raise_obsolete v1.5.4 v1.5.4-0.20240701034025-d67f41855da4
yes_ "current v1.6.0, raise to a pseudo-version of v1.5.4: obsolete" raise_obsolete v1.6.0 v1.5.4-0.20240701034025-d67f41855da4
no_  "current v1.5.3, raise to a pseudo-version of v1.5.4: the raise runs" raise_obsolete v1.5.3 v1.5.4-0.20240701034025-d67f41855da4
yes_ "v1.2.3-rc.10 is above v1.2.3-rc.9" semver_ge v1.2.3-rc.10 v1.2.3-rc.9
no_  "v1.2.3-rc.9 is below v1.2.3-rc.10" semver_ge v1.2.3-rc.9 v1.2.3-rc.10
yes_ "v1.2.3-rc.1 is above v1.2.3-beta.7 (ASCII order)" semver_ge v1.2.3-rc.1 v1.2.3-beta.7
yes_ "a numeric identifier ranks below an alphanumeric one" semver_ge v1.2.3-rc.a v1.2.3-rc.99
yes_ "the longer list ranks higher: v1.2.3-rc.1.1 above v1.2.3-rc.1" semver_ge v1.2.3-rc.1.1 v1.2.3-rc.1
no_  "the shorter list ranks lower: v1.2.3-rc.1 below v1.2.3-rc.1.1" semver_ge v1.2.3-rc.1 v1.2.3-rc.1.1
yes_ "a later pseudo-version is above an earlier one" semver_ge v1.2.3-0.20240702000000-aaaaaaaaaaaa "${PSEUDO}"
no_  "an earlier pseudo-version is below a later one" semver_ge "${PSEUDO}" v1.2.3-0.20240702000000-aaaaaaaaaaaa
yes_ "build metadata is ignored" semver_ge v1.2.3+incompatible v1.2.3
yes_ "v1.10.0 is above v1.9.0 (numeric core)" semver_ge v1.10.0 v1.9.0
expect_fail "a version that is not semantic is refused" "not a semantic version" semver_ge main v1.2.3

# update.sh loads the file that is tested here
grep -q 'tools/semver.sh' ci/tools/update.sh && ok "update.sh sources ci/tools/semver.sh" || fail "update.sh sources ci/tools/semver.sh"

finish_tests "tools-update tests"
