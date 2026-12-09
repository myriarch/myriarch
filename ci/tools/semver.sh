# shellcheck shell=bash
# Copyright The Myriarch Authors
# SPDX-License-Identifier: Apache-2.0

# Version comparison in the order of Go module versions (semantic versioning 2.0.0), sourced by ci/tools/update.sh and
# ci/tests/tools-update-test.sh. It defines a function and has no other effect.
#
#   semver_ge a b     status 0 when a >= b
#
# A release ranks above its pre-releases, and a pseudo-version (v1.2.3-0.20240701034025-d67f41855da4) is a pre-release of
# v1.2.3. The identifiers of a pre-release compare one by one: numeric ones numerically and below the others, the others in
# ASCII order; when all preceding identifiers are equal, the shorter list ranks lower. Build metadata ("+...") is ignored.
# sort -V cannot do this: it ranks v1.2.3-rc.1 and a pseudo-version above v1.2.3. The comparison runs in python3 -I.
semver_ge() {
  python3 -I -c '
import re, sys

def parse(v):
    m = re.fullmatch(r"v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?", v)
    if not m:
        sys.exit("semver_ge: not a semantic version: %r" % v)
    core = tuple(int(x) for x in m.group(1, 2, 3))
    pre = m.group(4)
    if pre is None:
        return core, None
    return core, [(0, int(i), "") if i.isdigit() else (1, 0, i) for i in pre.split(".")]

def key(v):
    core, pre = parse(v)
    # a release (no pre-release) ranks above every pre-release of the same core; a list ranks lower when it is a prefix
    return core, (1, []) if pre is None else (0, pre)

sys.exit(0 if key(sys.argv[1]) >= key(sys.argv[2]) else 1)
' "$1" "$2"
}
