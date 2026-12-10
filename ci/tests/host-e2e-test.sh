#!/usr/bin/env bash
# shellcheck disable=SC2015  # "A && ok || fail": ok/fail are counters and never fail
# Copyright The Myriarch Authors
# SPDX-License-Identifier: Apache-2.0

# Test of the harness of the host end-to-end test (scripts/host-e2e). The scenarios change the machine they run on and run on a
# throwaway runner of GitHub Actions only, so this test covers what can be proven without such a machine:
#   - the guard: no scenario, no sudo and no installation without CI=true, HOST_E2E=1, Linux, a user other than root, passwordless
#     sudo and a host without a trace of an earlier installation (the commands uname, id, sudo, pgrep, ss and systemctl are stand-ins
#     on PATH, so the same cases run on macOS and on Linux), that the one gate for host changes (he_sudo) checks it again and that
#     no script of the harness uses the word sudo anywhere else (a static check, proven with every form of a call planted in a copy
#     of the scripts);
#   - the waiting for state that the server derives on its tick (he_settle, he_target_phase, he_package_status), against canned
#     answers of the REST helper;
#   - the artifacts: the scrubber removes tokens, credentials, DSNs, cookies and private keys, the upload directory holds the
#     allow-listed files only (never the token file, the cookie jar, the keys, the database or the templates), a secret in it
#     removes it, collecting them twice gives the same directory, and a failed scenario saves them right after the diagnostics, before
#     it stops anything (a runner that cancels a step kills the script a few seconds later);
#   - the pieces that need no host: the throwaway CA (SAN, chain, validity), the https file server (listing, traversal, methods, a
#     wrong CA), the update-wait tuning of the updater template, the GitOps fixture, the versions against ci/versions.env.
# The scenario itself is proven by the workflow .github/workflows/host-e2e.yml on a runner; the workflow shape and its artifact
# allow-list are checked by workflow-artifacts-test.sh. No network access, no containers; Go is needed for the fixture and the template
# check (they are skipped without it).
set -uo pipefail
# shellcheck source=ci/tests/lib-test.sh
. "$(dirname "${BASH_SOURCE[0]}")/lib-test.sh"
need_cmd python3
HE="${ROOT}/scripts/host-e2e"
LIB="${HE}/lib.sh"
export HOST_E2E_DIR="${TEST_TMP}/work"
W="${TEST_TMP}"

# ---- stand-ins for the commands the guard asks, first on PATH of the cases that use STUBS ------------------------------------
STUBS="${W}/stubs"
mkdir -p "${STUBS}"
cat > "${STUBS}/uname" <<'STUB'
#!/bin/sh
case "$1" in -s) echo "${FAKE_UNAME:-Linux}" ;; -m) echo x86_64 ;; *) echo "${FAKE_UNAME:-Linux}" ;; esac
STUB
cat > "${STUBS}/id" <<'STUB'
#!/bin/sh
# id -u: the user id of the fake user; id -u NAME: that user exists only when FAKE_USER_OTELCOL is set
if [ "$#" = 2 ]; then [ -n "${FAKE_USER_OTELCOL:-}" ] && [ "$2" = otelcol ] && { echo 998; exit 0; }; exit 1; fi
echo "${FAKE_UID:-1000}"
STUB
cat > "${STUBS}/sudo" <<'STUB'
#!/bin/sh
echo "$*" >> "${FAKE_SUDO_LOG:-/dev/null}"
[ -z "${FAKE_NO_SUDO:-}" ] || exit 1
[ "$1" != -n ] || shift
exec "$@"
STUB
cat > "${STUBS}/pgrep" <<'STUB'
#!/bin/sh
# pgrep -x NAME: a process only for the names in FAKE_PROCESSES (comm, cut to 15 characters)
for n in ${FAKE_PROCESSES:-}; do [ "$(printf '%.15s' "$n")" = "$2" ] && { echo 4242; exit 0; }; done
exit 1
STUB
cat > "${STUBS}/ss" <<'STUB'
#!/bin/sh
[ -z "${FAKE_LISTENER:-}" ] || printf 'LISTEN 0 4096 127.0.0.1:%s 0.0.0.0:*\n' "${FAKE_LISTENER}"
STUB
cat > "${STUBS}/systemctl" <<'STUB'
#!/bin/sh
# list-unit-files: a line for FAKE_UNIT, and with FAKE_UNIT_FOOTER the summary line that systemctl prints without --no-legend
[ -z "${FAKE_UNIT:-}" ] || printf '%s enabled enabled\n' "${FAKE_UNIT}"
[ -z "${FAKE_UNIT_FOOTER:-}" ] || printf '\n0 unit files listed.\n'
STUB
chmod +x "${STUBS}"/*

# a shell with the stand-ins in front, the library sourced and the given command run
in_lib() { # [VAR=value...] -- command...
  local envs=()
  while [ "$#" -gt 0 ] && [ "$1" != -- ]; do envs+=("$1"); shift; done
  shift
  env ${envs[@]+"${envs[@]}"} PATH="${STUBS}:${PATH}" bash -c '. "$1"; shift; "$@"' _ "${LIB}" "$@"
}

# ---- the library has no side effect when it is sourced ---------------------------------------------------------------------------
OUT="$(env -u CI -u HOST_E2E bash -c ". '${LIB}'" 2>&1)"
[ -z "${OUT}" ] && [ ! -e "${HOST_E2E_DIR}" ] && ok "sourcing lib.sh prints nothing and creates nothing" || fail "sourcing lib.sh has side effects: '${OUT}'"
t_syntax_32() { /bin/bash -n "${LIB}" && /bin/bash -n "${HE}/linux.sh"; }
expect_ok "lib.sh and linux.sh are valid for the bash of the system" t_syntax_32

# ---- the guard of the entry point ------------------------------------------------------------------------------------------------
t_noargs() { env -u CI -u HOST_E2E bash "${HE}/linux.sh"; }
expect_fail "linux.sh without a scenario prints the usage and fails" "usage: scripts/host-e2e/linux.sh" t_noargs
t_help() { env -u CI -u HOST_E2E bash "${HE}/linux.sh" --help; }
expect_ok "linux.sh --help works anywhere" t_help
case "${OUT}" in *"scenarios: manual"*) ok "... and lists the scenarios" ;; *) fail "the usage does not list the scenario manual: ${OUT}" ;; esac
t_unknown() { env -u CI -u HOST_E2E bash "${HE}/linux.sh" nonsense; }
expect_fail "an unknown scenario is refused" "unknown scenario 'nonsense'" t_unknown
t_no_ci() { env -u CI -u HOST_E2E bash "${HE}/linux.sh" manual; }
expect_fail "linux.sh manual without CI=true refuses to run" "refusing to run: CI=true is not set" t_no_ci
t_no_he() { env -u HOST_E2E CI=true bash "${HE}/linux.sh" manual; }
expect_fail "linux.sh manual with CI=true but without HOST_E2E=1 refuses to run" "refusing to run: HOST_E2E=1 is not set" t_no_he
t_up_help() { env -u CI -u HOST_E2E bash "${HE}/linux.sh" --help; }
expect_ok "the usage lists the scenario upgrade" t_up_help
case "${OUT}" in *"upgrade"*) ok "... upgrade is a known scenario" ;; *) fail "the usage does not list the scenario upgrade: ${OUT}" ;; esac
t_up_no_ci() { env -u CI -u HOST_E2E bash "${HE}/linux.sh" upgrade; }
expect_fail "linux.sh upgrade without CI=true refuses to run" "refusing to run: CI=true is not set" t_up_no_ci
t_up_no_he() { env -u HOST_E2E CI=true bash "${HE}/linux.sh" upgrade; }
expect_fail "linux.sh upgrade without HOST_E2E=1 refuses to run" "refusing to run: HOST_E2E=1 is not set" t_up_no_he
PREV="$(sed -n 's/^UPGRADE_PREVIOUS_VERSION=//p' "${ROOT}/hack/kind/versions.env")"
[[ "${PREV}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] && ok "UPGRADE_PREVIOUS_VERSION of hack/kind/versions.env is x.y.z (${PREV})" || fail "UPGRADE_PREVIOUS_VERSION '${PREV}' is not x.y.z"
t_ci_false() { env CI=false HOST_E2E=1 bash "${HE}/linux.sh" manual; }
expect_fail "CI=false is not CI" "CI=true is not set" t_ci_false
[ ! -e "${HOST_E2E_DIR}" ] && ok "... and none of the refusals created the work directory" || fail "a refusal left ${HOST_E2E_DIR}"

# ---- the guard functions, with stand-ins for the commands -------------------------------------------------------------------------
t_other_os() { in_lib CI=true HOST_E2E=1 FAKE_UNAME=Darwin -- he_require_ci; }
expect_fail "another operating system is refused" "this is not Linux" t_other_os
t_root() { in_lib CI=true HOST_E2E=1 FAKE_UID=0 -- he_require_ci; }
expect_fail "root is refused" "refusing to run as root" t_root
t_ok_guard() { in_lib CI=true HOST_E2E=1 -- he_require_ci; }
expect_ok "CI=true, HOST_E2E=1, Linux and a normal user pass the guard" t_ok_guard
t_nosudo() { in_lib CI=true HOST_E2E=1 FAKE_NO_SUDO=1 -- he_require_sudo; }
expect_fail "a host without passwordless sudo is refused" "passwordless sudo is needed" t_nosudo
SUDO_LOG="${W}/sudo.log"; : > "${SUDO_LOG}"
expect_fail "he_sudo, the one gate for changes of the host, checks the guard itself" "CI=true is not set" env -u CI -u HOST_E2E PATH="${STUBS}:${PATH}" FAKE_SUDO_LOG="${SUDO_LOG}" bash -c ". '${LIB}'; he_sudo true"
[ ! -s "${SUDO_LOG}" ] && ok "... and sudo was not called" || fail "sudo was called without the guard: $(cat "${SUDO_LOG}")"
t_sudo_ci() { in_lib CI=true HOST_E2E=1 FAKE_SUDO_LOG="${SUDO_LOG}" -- he_sudo true; }
expect_ok "he_sudo runs the command through sudo -n when the guard passes" t_sudo_ci
grep -q '^-n true$' "${SUDO_LOG}" && ok "... without a password prompt (sudo -n)" || fail "sudo was not called with -n: $(cat "${SUDO_LOG}")"

# ---- the digest of a file that holds a secret: unreadable, unchanged or changed, and never the digest itself -----------------------
DG_A="${W}/digest-a"; printf 'one' > "${DG_A}"
DG_ONE="$(in_lib CI=true HOST_E2E=1 -- he_file_digest "${DG_A}")"
[[ "${DG_ONE}" =~ ^[0-9a-f]{64}$ ]] && ok "he_file_digest prints the SHA-256 of a readable file" || fail "he_file_digest of a readable file: '${DG_ONE}'"
printf 'two' > "${DG_A}"
DG_TWO="$(in_lib CI=true HOST_E2E=1 -- he_file_digest "${DG_A}")"
state() { in_lib -- he_digest_state "$@"; }
[ "$(state "${DG_ONE}" "${DG_ONE}")" = unchanged ] && ok "he_digest_state: the same digest is unchanged" || fail "he_digest_state unchanged"
[ "$(state "${DG_ONE}" "${DG_TWO}")" = changed ] && ok "he_digest_state: another digest is changed" || fail "he_digest_state changed"
DG_NONE="$(in_lib CI=true HOST_E2E=1 -- he_file_digest "${W}/digest-missing" 2> /dev/null)"
[ -z "${DG_NONE}" ] && ok "he_file_digest of an unreadable file is empty" || fail "he_file_digest of a missing file: '${DG_NONE}'"
[ "$(state "${DG_NONE}" "${DG_ONE}")" = unreadable ] && [ "$(state "${DG_ONE}" "${DG_NONE}")" = unreadable ] && [ "$(state "" "")" = unreadable ] \
  && ok "he_digest_state: an empty digest on either side is unreadable, also when both are empty" || fail "he_digest_state unreadable"
[ "$(state "${DG_ONE}" "not-a-digest")" = unreadable ] && ok "he_digest_state: a malformed digest is unreadable" || fail "he_digest_state malformed"

# ---- no script of the harness calls sudo except through the gate -------------------------------------------------------------------
# Every change of the host goes through he_sudo, which checks the guard again before it calls sudo. A static check keeps it so. In
# every shell and Python file and every executable below the directory of the harness, the word sudo (standing alone: he_sudo,
# he_require_sudo, sudoers and FAKE_NO_SUDO are other words) may appear on a comment line and in exactly two places: the probe of
# he_require_sudo, a line of its own, and the gate he_sudo. The check does not try to find out where a command stands, so a call is
# found whatever its options are and wherever it comes from: at the start of a line, after a pipe or ; && ||, after env, exec,
# command, xargs or timeout, behind a wrapper function of the harness (he_retry 3 sudo ...), inside bash -c '...', in a command
# substitution and in an assignment (S=sudo). A message that names the word is found too (a message names he_sudo), and so is a
# trailing comment (a # inside a string is no comment). A new place that needs root is a new reviewed entry here, not a quiet
# addition. This is a net against changes by mistake; whoever hides the word on purpose is a matter for the review.
SUDO_WORD_RE='(^|[^[:alnum:]_])sudo(edit)?($|[^[:alnum:]_])'
# sudo_words DIR: "path:line:text" (path relative to DIR, text without its indentation) for every line that has the word and is not a
# comment line
sudo_words() {
  local dir="$1" f rel line
  find "${dir}" -type f \( -name '*.sh' -o -name '*.bash' -o -name '*.py' -o -perm -100 \) | sort | while IFS= read -r f; do
    rel="${f#"${dir}"/}"
    grep -nE "${SUDO_WORD_RE}" "${f}" | grep -vE '^[0-9]+:[[:space:]]*#' | while IFS= read -r line; do
      printf '%s:%s:%s\n' "${rel}" "${line%%:*}" "$(printf '%s' "${line#*:}" | sed 's/^[[:space:]]*//')"
    done
  done
}
# sudo_report DIR: one line for each place that is not allowed and one for each of the two places that is missing or there twice;
# nothing means the directory is as it should be
sudo_report() {
  local line file rest text message probe=0 gate=0 out="" words
  local message_re='^"[^"$`;&|\\]*"$'
  words="$(sudo_words "$1")"
  while IFS= read -r line; do
    [ -n "${line}" ] || continue
    file="${line%%:*}"; rest="${line#*:}"; text="${rest#*:}"
    case "${file}:${text}" in
      'lib.sh:sudo -n true 2>/dev/null || he_die "'*)
        # the message is one double-quoted string: nothing can follow it on the line
        message="${text#'sudo -n true 2>/dev/null || he_die '}"
        if [[ "${message}" =~ ${message_re} ]]; then probe=$((probe + 1)); else out="${out}${line}"$'\n'; fi ;;
      'lib.sh:sudo -n "$@"') gate=$((gate + 1)) ;;
      *) out="${out}${line}"$'\n' ;;
    esac
  done <<< "${words}"
  [ "${probe}" = 1 ] || out="${out}expected the probe 'sudo -n true ... || he_die ...' of he_require_sudo once in lib.sh, found ${probe}"$'\n'
  [ "${gate}" = 1 ] || out="${out}expected the gate 'sudo -n \"\$@\"' of he_sudo once in lib.sh, found ${gate}"$'\n'
  printf '%s' "${out}"
}
sudo_gate_check() { # DIR: fails and names the places when the directory is not as it should be
  local report
  report="$(sudo_report "$1")"
  [ -z "${report}" ] && return 0
  printf 'the word sudo is used outside of the gate (only the probe of he_require_sudo and he_sudo itself may use it; go through he_sudo, and name he_sudo in a message):\n%s\n' "${report}" >&2
  return 1
}
expect_ok "sudo is called in two places only: the probe of he_require_sudo and the gate he_sudo" sudo_gate_check "${HE}"
# a copy of the scripts with one line more at the end of a file (lib.sh unless a second argument names another one)
PLANT="${W}/sudo-plant"
plant() { # line [file]
  rm -rf "${PLANT}"
  mkdir -p "${PLANT}"
  cp "${HE}"/*.sh "${HE}"/*.py "${PLANT}/"
  printf '%s\n' "$1" >> "${PLANT}/${2:-lib.sh}"
}
plant_check() { plant "$@"; sudo_gate_check "${PLANT}"; }
LIB_NEXT="$(($(wc -l < "${LIB}") + 1))"
SCENARIO_NEXT="$(($(wc -l < "${HE}/linux.sh") + 1))"
expect_fail "a direct call of sudo that a change adds to lib.sh is reported, with file and line" \
  "lib\\.sh:${LIB_NEXT}:sudo systemctl stop otelcol-supervisor\\.service" plant_check 'sudo systemctl stop otelcol-supervisor.service'
expect_fail "... also in the scenario script" "linux\\.sh:${SCENARIO_NEXT}:env sudo systemctl stop" \
  plant_check '  env sudo systemctl stop otelcol-supervisor.service' linux.sh
expect_fail "... and in the Python file" "httpsd\\.py:[0-9]+:subprocess\\.run" \
  plant_check 'subprocess.run(["sudo", "systemctl", "stop", "otelcol-supervisor.service"])' httpsd.py
expect_fail "... also when it is indented with a tab" "lib\\.sh:${LIB_NEXT}:sudo id" plant_check "$(printf '\tsudo id')"
expect_fail "a second copy of the gate is reported (it exists once)" "gate .* once in lib\\.sh, found 2" plant_check 'sudo -n "$@"'
expect_fail "the gate in another file is reported" "linux\\.sh:${SCENARIO_NEXT}:sudo -n" plant_check 'sudo -n "$@"' linux.sh
t_gate_missing() {
  plant 'true'
  grep -vxF '  sudo -n "$@"' "${LIB}" > "${PLANT}/lib.sh"
  sudo_gate_check "${PLANT}"
}
expect_fail "a harness without its gate is reported too" "gate .* once in lib\\.sh, found 0" t_gate_missing
# a call tacked on to one of the two allowed lines is not allowed with it
t_probe_extended() {
  plant 'true'
  sed 's#^\(  sudo -n true 2>/dev/null || he_die ".*"\)$#\1; sudo systemctl stop otelcol-supervisor.service#' "${LIB}" > "${PLANT}/lib.sh"
  sudo_gate_check "${PLANT}"
}
expect_fail "a call tacked on to the probe line is reported" "lib\\.sh:[0-9]+:sudo -n true 2>/dev/null \\|\\| he_die .*; sudo systemctl stop" t_probe_extended
t_gate_extended() {
  plant 'true'
  sed 's#^  sudo -n "\$@"$#  sudo -n "$@"; sudo systemctl stop otelcol-supervisor.service#' "${LIB}" > "${PLANT}/lib.sh"
  sudo_gate_check "${PLANT}"
}
expect_fail "a call tacked on to the gate line is reported" "lib\\.sh:[0-9]+:sudo -n .*; sudo systemctl stop" t_gate_extended
# a new file is looked at whatever it is called, when it is a script (an extension of a shell or Python file, or executable)
t_plant_executable() { plant 'true'; printf '#!/bin/sh\nsudo id\n' > "${PLANT}/bundle"; chmod +x "${PLANT}/bundle"; sudo_gate_check "${PLANT}"; }
expect_fail "sudo in an executable without an extension is reported" "bundle:2:sudo id" t_plant_executable
expect_fail "... and in a .bash file" "helper\\.bash:1:sudo id" plant_check 'sudo id' helper.bash
# every way to call sudo that the check is meant to see, one per line, each planted in a copy of the scripts: all of them are reported
SUDO_FOUND=0; SUDO_MISSED=""
while IFS= read -r variant; do
  [ -n "${variant}" ] || continue
  want="${variant#"${variant%%[![:space:]]*}"}"
  report="$(plant_check "${variant}" 2>&1)"
  if printf '%s\n' "${report}" | grep -qxF "lib.sh:${LIB_NEXT}:${want}"; then SUDO_FOUND=$((SUDO_FOUND + 1)); else SUDO_MISSED="${SUDO_MISSED} [${variant}]"; fi
done <<'VARIANTS'
sudo systemctl stop otelcol-supervisor.service
  sudo -n systemctl stop otelcol-supervisor.service
sudo
env sudo systemctl stop x
env -i A=b sudo id
command sudo -n true
exec sudo /bin/true
xargs sudo rm
timeout 5 sudo id
nohup sudo sleep 1 &
he_retry 3 sudo apt-get update
true && sudo rm -rf /opt/myriarch
true || sudo rm -rf /opt/myriarch
true; sudo rm -rf /opt/myriarch
echo x | sudo tee /etc/x
echo x |sudo tee /etc/x
x="$(sudo cat /etc/shadow)"
x=`sudo id`
(sudo id)
{ sudo id; }
! sudo id
if sudo -n true; then :; fi
  then sudo id
for i in 1; do sudo id; done
case $1 in a) sudo id ;; esac
bash -c 'sudo id'
bash -lc "cd /; sudo id"
eval "sudo id"
S=sudo
SUDO="sudo -n"
SUDO=(sudo -n)
FOO=1 sudo id
/usr/bin/sudo id
\sudo id
"sudo" id
'sudo' id
sudo -u root id
sudo "$@"
sudoedit /etc/myriarch/myriarch.env
command -v sudo
he_die "needs sudo"
echo "run it with sudo"
sleep 1 # sudo
VARIANTS
[ -z "${SUDO_MISSED}" ] && ok "every way to call sudo is reported when it is added to lib.sh (${SUDO_FOUND} variants)" || fail "not reported:${SUDO_MISSED}"
# what is no use of the word: other words that contain it, and comment lines
SUDO_QUIET=0; SUDO_LOUD=""
while IFS= read -r variant; do
  [ -n "${variant}" ] || continue
  if [ -z "$(plant_check "${variant}" 2>&1)" ]; then SUDO_QUIET=$((SUDO_QUIET + 1)); else SUDO_LOUD="${SUDO_LOUD} [${variant}]"; fi
done <<'VARIANTS'
he_sudo systemctl stop otelcol-supervisor.service
he_sudo
he_require_sudo
# sudo is not called here
    # env sudo systemctl stop x
local use_sudo=1
no_sudo=1
sudo_calls=0
FAKE_NO_SUDO=1
SUDO_ASKPASS=/nonexistent
cat /etc/sudoers
ls /etc/sudoers.d
visudo -c
echo pseudo
VARIANTS
[ -z "${SUDO_LOUD}" ] && ok "other words that contain sudo, and comment lines, are not reported (${SUDO_QUIET} lines)" || fail "reported, but no use of sudo:${SUDO_LOUD}"
rm -rf "${PLANT}"

# ---- a fresh host: no trace of an installation -----------------------------------------------------------------------------------
FS="${W}/fs"
mkdir -p "${FS}"
t_fresh() { in_lib CI=true HOST_E2E=1 HE_FS_ROOT="${FS}" -- he_require_fresh_host; }
expect_ok "a host without a trace of an installation is fresh" t_fresh
left() { in_lib CI=true HOST_E2E=1 HE_FS_ROOT="${FS}" "$@" -- he_host_leftovers; }
mkdir -p "${FS}/opt/myriarch"
OUT="$(left)"; [ "${OUT}" = "path /opt/myriarch" ] && ok "a directory of an earlier installation is reported" || fail "leftovers: '${OUT}'"
t_not_fresh() { in_lib CI=true HOST_E2E=1 HE_FS_ROOT="${FS}" -- he_require_fresh_host; }
expect_fail "a host with an installation is not fresh: refused, with the traces" "this host is not fresh.*path /opt/myriarch" t_not_fresh
rmdir "${FS}/opt/myriarch" "${FS}/opt"
mkdir -p "${FS}/etc/systemd/system/multi-user.target.wants"
ln -s /nowhere "${FS}/etc/systemd/system/multi-user.target.wants/otelcol-supervisor.service"
OUT="$(left)"; case "${OUT}" in *"otelcol-supervisor.service"*) ok "a dangling unit symlink is a trace" ;; *) fail "the unit symlink is not reported: '${OUT}'" ;; esac
rm -rf "${FS:?}/etc"
OUT="$(left FAKE_USER_OTELCOL=1)"; [ "${OUT}" = "user otelcol" ] && ok "the service user is a trace" || fail "leftovers with the user: '${OUT}'"
OUT="$(left FAKE_PROCESSES='myriarch-updater')"; case "${OUT}" in "process myriarch-updater (pid 4242)") ok "a running updater is found by its comm (cut to 15 characters)" ;; *) fail "the updater process is not reported: '${OUT}'" ;; esac
OUT="$(left FAKE_PROCESSES='opampsupervisor otelcol-contrib')"; [ "$(printf '%s\n' "${OUT}" | wc -l | tr -d ' ')" = 2 ] && ok "a running supervisor and collector are traces" || fail "processes: '${OUT}'"
OUT="$(left FAKE_LISTENER=13133)"; [ "${OUT}" = "listener 127.0.0.1:13133" ] && ok "a listener on the health port of the collector is a trace" || fail "listener: '${OUT}'"
OUT="$(left FAKE_LISTENER=8080)"; [ -z "${OUT}" ] && ok "other ports are not" || fail "port 8080 reported: '${OUT}'"
OUT="$(left FAKE_UNIT=myriarch-updater.service)"; [ "${OUT}" = "unit-file myriarch-updater.service" ] && ok "an installed unit file (a package) is a trace" || fail "unit file: '${OUT}'"
OUT="$(left FAKE_UNIT_FOOTER=1)"; [ -z "${OUT}" ] && ok "the summary line of systemctl, without a unit, is not a trace" || fail "the footer of systemctl is reported: '${OUT}'"

# ---- identifiers from internal/brand ----------------------------------------------------------------------------------------------
brand() { bash -c ". '${LIB}'; he_brand $1"; }
for pair in ServerBinary:myriarchd UpdaterBinary:myriarch-updater CLIBinary:myrctl; do
  c="${pair%%:*}"; d="${pair#*:}"
  [ "$(brand "${c}")" = "${d}" ] && [ -d "${ROOT}/cmd/${d}" ] && ok "he_brand ${c} is the name of cmd/${d}" || fail "he_brand ${c} is '$(brand "${c}")', expected ${d}"
done
[ -n "$(brand CSRFCookie)" ] && [ -n "$(brand SessionCookie)" ] && [ -n "$(brand UpdateHealthComponent)" ] && ok "he_brand finds the cookies and the update health component" || fail "he_brand does not find the cookies"
[ "$(brand NoSuchConstant)" = "" ] && ok "he_brand prints nothing for an unknown constant" || fail "he_brand NoSuchConstant printed something"

# ---- state that the server derives on its tick: he_settle and the getters --------------------------------------------------------
# The engine of the rollouts derives the phase and the steps of a target on its tick, after the last report of the updater, and the
# API returns the stored copy; a package status is a message of its own. A check that reads such state at a fixed moment fails on
# the runs where the read comes first, so a scenario waits for it with he_settle, which records PASS or FAIL.
api_says() { # JSON function args...: runs the function of the library with a REST helper that answers with the JSON
  local json="$1"
  shift
  STUB_JSON="${json}" bash -c 'set -o pipefail; . "$1"; shift; he_api() { printf "%s" "${STUB_JSON}"; }; "$@"' _ "${LIB}" "$@" 2>/dev/null
}
TARGET_ENDED='{"items":[{"status":"failed","progress":{"phase":"rolled_back","steps":[{"name":"health_check","status":"failed"},{"name":"rolling_back","status":"done"}]}}]}'
GOT="$(api_says "${TARGET_ENDED}" he_target_phase r1)"
[ "${GOT}" = rolled_back ] && ok "he_target_phase reads the stored phase of the first target" || fail "he_target_phase: '${GOT}'"
GOT="$(api_says "${TARGET_ENDED}" he_steps_of r1)"
[ "${GOT}" = "health_check:failed,rolling_back:done" ] && ok "... and he_steps_of the steps of the same target" || fail "he_steps_of: '${GOT}'"
GOT="$(api_says '{"items":[{"status":"running"}]}' he_target_phase r1)"
[ -z "${GOT}" ] && ok "he_target_phase prints nothing for a target without progress" || fail "he_target_phase of a target without progress: '${GOT}'"
GOT="$(api_says '{"items":[]}' he_target_phase r1)"
[ -z "${GOT}" ] && ok "... nor for a rollout without targets" || fail "he_target_phase of a rollout without targets: '${GOT}'"
GOT="$(api_says '' he_target_phase r1)"
[ -z "${GOT}" ] && ok "... nor when the server does not answer" || fail "he_target_phase of an empty answer: '${GOT}'"
GOT="$(api_says '{"agent":{"packageStatus":{"packages":{"":{"status":"install_failed"}}}}}' he_package_status u1)"
[ "${GOT}" = install_failed ] && ok "he_package_status reads the status of the collector package" || fail "he_package_status: '${GOT}'"
GOT="$(api_says '{"agent":{}}' he_package_status u1)"
[ "${GOT}" = none ] && ok "... and says none before the first report" || fail "he_package_status without a report: '${GOT}'"
# jq writes a long body in more than one write. With "jq | grep -q" under pipefail grep ends at the match, the next write of jq
# fails with SIGPIPE, and the predicate failed. The sample is about 900 KB (below the 1 MiB the server stores), much more than a
# pipe holds, so that jq blocks in its write and the failure of the old form does not depend on the scheduler. It is served from a
# file: a body that size does not fit into the environment of a process.
LONG_FILE="${W}/long-effective-config.json"
python3 -I -c 'import json; print(json.dumps({"body": "processors:\n  batch:\n    timeout: 7s\n" + "# padding of the effective configuration\n" * 22000}))' > "${LONG_FILE}"
[ "$(wc -c < "${LONG_FILE}")" -gt 800000 ] && ok "the sample of an effective configuration is far longer than a pipe holds" || fail "the sample has $(wc -c < "${LONG_FILE}") bytes"
api_says_file() { # file function args...: like api_says, with the answer read from a file
  local file="$1"
  shift
  STUB_FILE="${file}" bash -c 'set -o pipefail; . "$1"; shift; he_api() { cat "${STUB_FILE}"; }; "$@"' _ "${LIB}" "$@" 2>/dev/null
}
api_says_file "${LONG_FILE}" he_effective_config_has a1 'timeout: 7s' && ok "he_effective_config_has finds the text near the start of a very long body" || fail "he_effective_config_has missed 'timeout: 7s' in a long body"
api_says_file "${LONG_FILE}" he_effective_config_has a1 'timeout: 5s' && fail "he_effective_config_has found a text that is not in the body" || ok "... and does not find a text that is not there"
api_says '{"body":"processors:\n  batch:\n    timeout: 7s\n"}' he_effective_config_has a1 'timeout: 7s' && ok "... nor does it miss it in a short body" || fail "he_effective_config_has missed 'timeout: 7s' in a short body"
api_says '{"message":"agent a1 has not reported an effective config"}' he_effective_config_has a1 'timeout: 7s' && fail "he_effective_config_has found a text in an answer without a body" || ok "... and it is false for an answer without a body"

# a getter that says rolling_back twice and rolled_back from the third call on; the counter is a file, because he_settle calls the
# getter in a subshell
cat > "${W}/getter-flip.sh" <<'GETTER'
#!/bin/sh
n="$(cat "$1" 2>/dev/null || echo 0)"
echo $((n + 1)) > "$1"
if [ "${n}" -ge 2 ]; then echo rolled_back; else echo rolling_back; fi
GETTER
SETTLE_RESULTS="${W}/settle-results.txt"
run_settle() { # shell commands: he_settle in a shell of its own, with the library and an empty results file; its status is the status
  : > "${SETTLE_RESULTS}"
  bash -c '. "$1"; HE_RESULTS="$2"; shift 2; eval "$*"' _ "${LIB}" "${SETTLE_RESULTS}" "$@" > /dev/null 2>&1
}
run_settle "he_settle 'state' 5 rolled_back echo rolled_back"; RC=$?
GOT="$(cat "${SETTLE_RESULTS}")"
case "${RC}:${GOT}" in "0:PASS|state|rolled_back, after "*" s") ok "he_settle returns at once when the state is there, and records PASS with the time it took" ;; *) fail "he_settle with the state there: status ${RC}, result '${GOT}'" ;; esac
rm -f "${W}/flip-count"
run_settle "he_settle 'state' 20 rolled_back sh '${W}/getter-flip.sh' '${W}/flip-count'"; RC=$?
GOT="$(cat "${SETTLE_RESULTS}")"
case "${RC}:${GOT}" in "0:PASS|state|rolled_back, after "*" s") ok "he_settle polls until the state is there (rolling_back, rolling_back, rolled_back)" ;; *) fail "he_settle with a state that comes late: status ${RC}, result '${GOT}'" ;; esac
[ "$(cat "${W}/flip-count")" = 3 ] && ok "... after exactly three reads" || fail "the getter was read $(cat "${W}/flip-count") times, expected 3"
run_settle "he_settle 'state' 1 rolled_back echo rolling_back"; RC=$?
GOT="$(cat "${SETTLE_RESULTS}")"
[ "${RC}" = 1 ] && [ "${GOT}" = "FAIL|state|wanted 'rolled_back', found 'rolling_back' after 1 s" ] && ok "he_settle fails when the time is up, and says what it found last" || fail "he_settle with a state that does not come: status ${RC}, result '${GOT}'"
run_settle "he_settle 'state' 1 rolled_back false"; RC=$?
GOT="$(cat "${SETTLE_RESULTS}")"
[ "${RC}" = 1 ] && [ "${GOT}" = "FAIL|state|wanted 'rolled_back', found '' after 1 s" ] && ok "... also when the getter fails (the server does not answer)" || fail "he_settle with a failing getter: status ${RC}, result '${GOT}'"
run_settle "he_settle 'state' 5 'a b' printf '%s %s' a b"; RC=$?
GOT="$(cat "${SETTLE_RESULTS}")"
[ "${RC}" = 0 ] && case "${GOT}" in "PASS|state|a b, after "*) true ;; *) false ;; esac && ok "... and it hands the arguments on to the getter" || fail "he_settle with arguments: status ${RC}, result '${GOT}'"

# ---- the scrubber ----------------------------------------------------------------------------------------------------------------
SECRET_IN="${W}/secrets.txt"
# the markers of the key block are put together here: the secret scan (gitleaks, rule private-key) reads a whole block in a file as a key
PEM_BEGIN='-----BEGIN'
PEM_END='-----END'
cat > "${SECRET_IN}" <<EOF
time=2026-10-15T10:39:45 level=WARN msg="DEV ONLY" dsn="postgres://myriarch:hunter2hunter2@127.0.0.1:54341/myriarch?sslmode=disable"
enrollmentToken=myre_AbCdEfGhIjKlMnOpQrStUvWxYz012345
api token myra_AbCdEfGhIjKlMnOpQrStUvWxYz012345 and download token myrd_eyJrIjoiaSJ9.AbCdEfGh-_
Authorization: Bearer abcdef0123456789abcdef
curl -H "authorization=Basic dXNlcjpwYXNzd29yZA==" https://example.com
Set-Cookie: myriarch_session=0123456789abcdef; Path=/; HttpOnly
Cookie: myriarch_csrf=zzzz1234; myriarch_session=yyyy5678
#HttpOnly_127.0.0.1	FALSE	/	TRUE	0	myriarch_session=plainvalue
${PEM_BEGIN} PRIVATE KEY-----
MIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQg1234567890abcdef
${PEM_END} PRIVATE KEY-----
level=INFO msg="starting myriarchd" version=v0.2.0 rollout=ok
EOF
SCRUBBED="$(bash -c ". '${LIB}'; he_scrub < '${SECRET_IN}'")"
for needle in hunter2hunter2 AbCdEfGhIjKlMnOpQrStUvWxYz012345 eyJrIjoiaSJ9 abcdef0123456789abcdef dXNlcjpwYXNzd29yZA== 0123456789abcdef zzzz1234 yyyy5678 plainvalue MIGHAgEAMBMG; do
  case "${SCRUBBED}" in *"${needle}"*) fail "the scrubber leaves '${needle}' in the text" ;; *) ok "scrubbed: ${needle%"${needle#????????}"}..." ;; esac
done
case "${SCRUBBED}" in *"level=INFO msg=\"starting myriarchd\" version=v0.2.0 rollout=ok"*) ok "... and ordinary log lines are kept" ;; *) fail "the scrubber changed an ordinary line: ${SCRUBBED}" ;; esac
case "${SCRUBBED}" in *"[private key removed]"*) ok "... a private key block becomes one marker" ;; *) fail "no marker for the private key" ;; esac
printf 'plain text without a secret\nline 2\n' > "${W}/plain.txt"
[ "$(bash -c ". '${LIB}'; he_scrub < '${W}/plain.txt'")" = "$(cat "${W}/plain.txt")" ] && ok "text without a secret passes unchanged" || fail "he_scrub changed plain text"

# ---- the artifacts: an allow-list, assembled and checked ---------------------------------------------------------------------------
TOKEN_VALUE="myre_ThisIsTheTokenOfTheTestRunOnly0123456789"
prepare_scenario_dir() { # a scenario directory with files that belong into the upload and files that never do
  local d="${HOST_E2E_DIR}/manual"
  rm -rf "${HOST_E2E_DIR}"
  bash -c ". '${LIB}'; he_init manual"
  mkdir -p "${d}/data/postgres" "${d}/gitops" "${d}/templates" "${d}/fixtures" "${HOST_E2E_DIR}/mirror/srv/mirror" "${HOST_E2E_DIR}/tls"
  printf '%s\n' "${TOKEN_VALUE}" > "${d}/enrollment-token"
  printf 'PASS|a check|evidence\nFAIL|another|oops\n' > "${d}/results.txt"
  printf 'dsn="postgres://u:p@h/db" token=%s\n' "${TOKEN_VALUE}" > "${d}/myriarchd.log"
  printf 'ok\n' > "${d}/validate.log"
  printf 'GET /x 200\n' > "${d}/mirror.log"
  printf 'GET /y 200\n' > "${d}/mirror-evil.log"
  printf 'killed otelcol-contrib pid 1\n' > "${d}/fault.log"
  printf '[myriarch-install] done\n' > "${d}/install-1.log"
  printf '[myriarch-install] ERROR [sigstore_verification_failed]\n' > "${d}/install-tampered.log"
  printf '[myriarch-install] uninstalled\n' > "${d}/uninstall-101010.log"
  printf 'journal line\n' > "${d}/diag/journal-otelcol-supervisor.txt"
  printf 'server: {}\n' > "${d}/diag/supervisor.yaml"
  printf '[]\n' > "${d}/api/agents.json"
  # these are never in the list
  printf 'jar\n' > "${d}/cookies"
  printf 'x\n' > "${d}/data/postgres/PG_VERSION"
  printf 'x\n' > "${d}/overlay.yaml"
  printf 'x\n' > "${d}/pids"
  printf 'secret\n' > "${d}/diag/myriarch.env"
  printf 'secret\n' > "${d}/diag/enrollment-token"
  printf 'x\n' > "${d}/templates/updater.yaml"
  printf 'x\n' > "${d}/gitops/fleet.yaml"
  printf 'x\n' > "${d}/fixtures/x.json"
  printf 'x\n' > "${d}/kubeconfig"
  printf 'big\n' > "${HOST_E2E_DIR}/mirror/srv/mirror/archive.tar.gz"
  printf 'key\n' > "${HOST_E2E_DIR}/tls/ca.key"
}
prepare_scenario_dir
OUT="$(bash -c ". '${LIB}'; HE_SCENARIO=manual; HE_DIR='${HOST_E2E_DIR}/manual'; HE_UP='${HOST_E2E_DIR}/upload/manual'; he_collect_artifacts" 2>&1)"
UP="${HOST_E2E_DIR}/upload/manual"
GOT="$(cd "${UP}" 2>/dev/null && find . -type f | sed 's|^\./||' | sort | tr '\n' ' ')"
WANT="api/agents.json diag/journal-otelcol-supervisor.txt diag/supervisor.yaml fault.log install-1.log install-tampered.log mirror-evil.log mirror.log myriarchd.log results.txt uninstall-101010.log validate.log "
[ "${GOT}" = "${WANT}" ] && ok "the upload directory holds exactly the allow-listed files" || fail "upload directory: got '${GOT}', expected '${WANT}' (${OUT})"
for f in enrollment-token cookies data overlay.yaml pids templates gitops fixtures kubeconfig diag/myriarch.env diag/enrollment-token tls mirror; do
  [ ! -e "${UP}/${f}" ] && ok "never uploaded: ${f}" || fail "${f} is in the upload directory"
done
grep -rq "${TOKEN_VALUE}" "${UP}" && fail "the token is in the upload directory" || ok "the token value is nowhere in the upload directory"
grep -q 'postgres://\[removed\]' "${UP}/myriarchd.log" && ok "the log was scrubbed on the way (DSN)" || fail "myriarchd.log was not scrubbed: $(cat "${UP}/myriarchd.log")"
# a secret that gets into the directory removes it
assert_clean() { bash -c ". '${LIB}'; HE_DIR='${HOST_E2E_DIR}/manual'; he_assert_no_secrets '${UP}'"; }
printf '%s\n' "${TOKEN_VALUE}" > "${UP}/stray.txt"
expect_fail "a token in the upload directory is found, and the directory is removed" "secret was found in the upload directory" assert_clean
[ ! -e "${UP}" ] && ok "... the upload directory is gone" || fail "the upload directory is still there"
mkdir -p "${UP}"; printf 'a line with myre_0123456789abcdef0123456789abcdef in it\n' > "${UP}/shape.txt"
expect_fail "something shaped like a token is found too" "secret was found in the upload directory" assert_clean
mkdir -p "${UP}"; printf '%s EC PRIVATE KEY-----\nabc\n%s EC PRIVATE KEY-----\n' "${PEM_BEGIN}" "${PEM_END}" > "${UP}/key.txt"
expect_fail "a private key is found" "secret was found in the upload directory" assert_clean
mkdir -p "${UP}"; cp "${HOST_E2E_DIR}/tls/ca.key" "${UP}/ca-key-copy.txt"
expect_fail "the content of a key file of the run is found" "secret was found in the upload directory" assert_clean
mkdir -p "${UP}"; printf 'clean\n' > "${UP}/clean.txt"
expect_ok "a clean directory passes" assert_clean

# ---- collecting twice, and a failed scenario saves the artifacts before it stops anything ---------------------------------------------
# A runner that cancels a step (for example when the step runs out of time) gives the script only a few seconds before it kills it. So
# he_finish_scenario collects the artifacts right after the diagnostics of a failure, before the slow part (the servers, the reset of
# the host), and again at the end, where the second copy replaces the first. The stand-ins below record the order of the calls and
# what the upload directory holds at each of them.
tree_digest() { ( cd "$1" && find . -type f | sort | while IFS= read -r f; do printf '== %s\n' "${f}"; cat "${f}"; done ); }
collect_now() { bash -c ". '${LIB}'; HE_SCENARIO=manual; HE_DIR='${HOST_E2E_DIR}/manual'; HE_UP='${HOST_E2E_DIR}/upload/manual'; he_collect_artifacts" 2>&1; }
prepare_scenario_dir
collect_now >/dev/null; FIRST="$(tree_digest "${UP}")"
collect_now >/dev/null; SECOND="$(tree_digest "${UP}")"
[ -n "${FIRST}" ] && [ "${FIRST}" = "${SECOND}" ] && ok "collecting the artifacts a second time gives the same upload directory" || fail "the second collection differs from the first"
printf 'stale\n' > "${UP}/stale.log"
collect_now >/dev/null
[ ! -e "${UP}/stale.log" ] && [ "$(tree_digest "${UP}")" = "${FIRST}" ] && ok "... and it starts from an empty directory (nothing stale is kept)" || fail "a stale file survived the collection"

finish_run() { # failed aborted noexec: the calls of he_finish_scenario in order, and what the upload directory holds at the time
  prepare_scenario_dir
  bash -c '
    . "$1"
    HE_SCENARIO=manual; HE_DIR="$2/manual"; HE_UP="$2/upload/manual"; HE_ACTIVE=1; HE_FAILED=$3; HE_ABORTED=$4; HE_TMP_NOEXEC=${5:-0}
    he_sudo() { echo "gate: $*"; }
    has() { if [ -f "${HE_UP}/$1" ]; then echo yes; else echo no; fi; }
    he_fault_stop() { echo "fault_stop"; }
    he_diag() { echo "diag"; printf "journal\n" > "${HE_DIR}/diag/journal-myriarch-updater.txt"; }
    he_stop_tracked() { echo "stop_tracked diag_saved=$(has diag/journal-myriarch-updater.txt)"; }
    he_host_leftovers() { echo "path /opt/myriarch"; }
    he_reset_host() { echo "reset $* uninstall_saved=$(has uninstall-120000.log)"; printf "uninstalled\n" > "${HE_DIR}/uninstall-120000.log"; }
    he_summary() { echo "summary diag_saved=$(has diag/journal-myriarch-updater.txt) uninstall_saved=$(has uninstall-120000.log)"; }
    he_finish_scenario
  ' _ "${LIB}" "${HOST_E2E_DIR}" "$1" "$2" "${3:-0}" 2>/dev/null
}
WANT_FAILED=$'fault_stop\ndiag\nstop_tracked diag_saved=yes\nreset quiet uninstall_saved=no\nsummary diag_saved=yes uninstall_saved=yes'
OUT="$(finish_run 1 0)"
[ "${OUT}" = "${WANT_FAILED}" ] && ok "a failed scenario saves the artifacts right after the diagnostics, before it stops anything, and again at the end" \
  || fail "failed scenario: $(printf '%s' "${OUT}" | tr '\n' '|')"
OUT="$(finish_run 0 1)"
[ "${OUT}" = "${WANT_FAILED}" ] && ok "... also a scenario that was cut short (aborted)" || fail "aborted scenario: $(printf '%s' "${OUT}" | tr '\n' '|')"
WANT_PASSED=$'fault_stop\nstop_tracked diag_saved=no\nreset quiet uninstall_saved=no\nsummary diag_saved=no uninstall_saved=yes'
OUT="$(finish_run 0 0)"
[ "${OUT}" = "${WANT_PASSED}" ] && ok "a scenario without a failure collects them once, at the end, and takes no diagnostics" || fail "passed scenario: $(printf '%s' "${OUT}" | tr '\n' '|')"

OUT="$(finish_run 0 0 1)"
[ "${OUT}" = "gate: umount -l /tmp"$'\n'"${WANT_PASSED}" ] && ok "a scenario that ends inside the noexec window of /tmp takes it away first" || fail "noexec window at the end: $(printf '%s' "${OUT}" | tr '\n' '|')"
body_of() { awk -v f="$2" '$0 ~ "^"f"\\(\\) *\\{" { on = 1 } on { print } on && /^}/ { exit }' "$1"; }
body_of "${LIB}" he_finish_scenario | grep -q 'he_tmp_noexec_off' && ok "he_finish_scenario takes the noexec window away" || fail "he_finish_scenario does not call he_tmp_noexec_off"

# ---- the noexec window of /tmp (the one-command scenario runs its command inside it) ----------------------------------------------
t_tag_before() {
  local t rc=0
  for t in v0.4.0 v0.3.9 v0.4.0-rc.2; do in_lib -- he_tag_before "${t}" 0.4.1 || { echo "${t} is before 0.4.1"; rc=1; }; done
  for t in v0.4.1 v0.4.1-rc.1 v0.10.0 v1.0.0 ""; do ! in_lib -- he_tag_before "${t}" 0.4.1 || { echo "'${t}' is not before 0.4.1"; rc=1; }; done
  return "${rc}"
}
expect_ok "he_tag_before: a tag below 0.4.1 is before it, a pre-release of 0.4.1 and an empty tag are not" t_tag_before
t_probe_exec_dir() { mkdir -p "${W}/probe"; ! in_lib -- he_tmp_is_noexec "${W}/probe" || return 1; [ -z "$(ls -A "${W}/probe")" ]; }
expect_ok "he_tmp_is_noexec: a directory that allows programs is not noexec, and the probe is removed" t_probe_exec_dir
noexec_calls() { # he_sudo-failure-pattern
  bash -c '. "$1"; pat="$2"; he_sudo() { echo "gate: $*"; case "$*" in *"${pat}"*) return 1 ;; esac; }; he_tmp_is_noexec() { return 0; }
    he_tmp_noexec_on && echo "on ${HE_TMP_NOEXEC}"; he_tmp_noexec_off && echo "off ${HE_TMP_NOEXEC}"; he_tmp_noexec_off && echo "again ${HE_TMP_NOEXEC}"' _ "${LIB}" "$1" 2>&1
}
WANT_ON=$'gate: mount --bind /tmp /tmp\ngate: mount -o remount,bind,noexec,nosuid,nodev /tmp\non 1\ngate: umount -l /tmp\noff 0\nagain 0'
OUT="$(noexec_calls never-matches)"
[ "${OUT}" = "${WANT_ON}" ] && ok "the noexec window is a bind mount that is remounted, and it is taken away once" || fail "noexec window: $(printf '%s' "${OUT}" | tr '\n' '|')"
OUT="$(noexec_calls remount)"
[ "${OUT}" = $'gate: mount --bind /tmp /tmp\ngate: mount -o remount,bind,noexec,nosuid,nodev /tmp\ngate: umount -l /tmp\noff 0\nagain 0' ] && ok "a remount that fails takes the bind mount away again" || fail "failed remount: $(printf '%s' "${OUT}" | tr '\n' '|')"
t_noexec_window() {
  local b on run off
  b="$(body_of "${HE}/linux.sh" scenario_one_command)"
  on="$(printf '%s\n' "${b}" | grep -n 'he_tmp_noexec_on' | head -n 1 | cut -d: -f1)"
  run="$(printf '%s\n' "${b}" | grep -n 'he_command_run' | head -n 1 | cut -d: -f1)"
  off="$(printf '%s\n' "${b}" | grep -n 'he_tmp_noexec_off' | head -n 1 | cut -d: -f1)"
  [ -n "${on}" ] && [ -n "${run}" ] && [ -n "${off}" ] && [ "${on}" -lt "${run}" ] && [ "${run}" -lt "${off}" ]
}
expect_ok "the one-command scenario runs its command inside the noexec window" t_noexec_window

# ---- /opt as on a host (the installer stops with directory_unsafe when /opt can be written by others) -----------------------------
# A stand-in for he_opt_state that answers with the states of FIRST and AFTER one after the other, he_sudo that only reports, and
# he_have that knows setfacl only when HAVE_SETFACL=1.
opt_default() { # first after have_setfacl
  bash -c '. "$1"; n="$5/opt-state.$$"; t_first="$2"; t_after="$3"; setfacl_there="$4"
    he_opt_state() { if [ ! -s "${n}" ]; then echo 1 > "${n}"; printf "%s" "${t_first}"; else printf "%s" "${t_after}"; fi; }
    he_sudo() { echo "gate: $*"; }
    he_have() { [ "$1" != setfacl ] || [ "${setfacl_there}" = 1 ]; }
    he_phys_dir() { printf "%s" "$1"; }
    he_log() { :; }
    he_die() { echo "die: $*"; exit 1; }
    he_host_opt_default /opt && echo ok; rm -f "${n}"' _ "${LIB}" "$1" "$2" "$3" "${W}" 2>&1
}
OUT="$(opt_default "drwxrwxrwx+ 0 0" "drwxr-xr-x 0 0" 1)"
[ "${OUT}" = $'gate: setfacl -b /opt\ngate: chown root:root /opt\ngate: chmod 0755 /opt\nok' ] && ok "a writable /opt with an ACL loses the ACL, goes to root:root and 0755, and passes" || fail "he_host_opt_default on a runner: $(printf '%s' "${OUT}" | tr '\n' '|')"
OUT="$(opt_default "drwxrwxrwx 1000 1000" "drwxr-xr-x 0 0" 0)"
[ "${OUT}" = $'gate: chown root:root /opt\ngate: chmod 0755 /opt\nok' ] && ok "without setfacl the owner and the mode are still set" || fail "he_host_opt_default without setfacl: $(printf '%s' "${OUT}" | tr '\n' '|')"
OUT="$(opt_default "drwxr-xr-x 0 0" "drwxr-xr-x 0 0" 1)"
[ "${OUT}" = "ok" ] && ok "a /opt as on a host is left alone: no call of sudo" || fail "he_host_opt_default on a host: $(printf '%s' "${OUT}" | tr '\n' '|')"
OUT="$(opt_default "drwxrwxrwx+ 0 0" "drwxrwxrwx+ 0 0" 1)"
case "${OUT}" in *"die: /opt is still drwxrwxrwx+ 0 0 after the change"*) ok "a /opt that stays unsafe ends the scenario" ;; *) fail "he_host_opt_default with a /opt that stays unsafe: $(printf '%s' "${OUT}" | tr '\n' '|')" ;; esac
case "${OUT}" in *$'\nok') fail "a /opt that stays unsafe did not stop the scenario" ;; *) ok "... and nothing after it runs" ;; esac
t_opt_state() { mkdir -p "${W}/optstate"; chmod 0755 "${W}/optstate"; [ "$(in_lib -- he_opt_state "${W}/optstate" | awk '{print substr($1, 1, 10), NF}')" = "drwxr-xr-x 3" ]; }
expect_ok "he_opt_state reads the mode string of a directory" t_opt_state
t_opt_order() { # he_host_opt_default is the line right after he_require_fresh_host, so it runs before anything installs
  local f body a n
  for f in "${LIB}:he_run_scenario" "${HE}/first-host.sh:main"; do
    body="$(body_of "${f%%:*}" "${f##*:}")"
    a="$(printf '%s\n' "${body}" | grep -n 'he_require_fresh_host' | head -n 1 | cut -d: -f1)"
    n="$(printf '%s\n' "${body}" | grep -n 'he_host_opt_default' | head -n 1 | cut -d: -f1)"
    [ -n "${a}" ] && [ -n "${n}" ] && [ "${n}" -eq $((a + 1)) ] || { echo "${f%%:*}"; return 1; }
  done
}
expect_ok "both entry points call he_host_opt_default right after he_require_fresh_host" t_opt_order
OUT="$(opt_default "drwxr-xr-x. 0 0" "drwxr-xr-x. 0 0" 1)"
[ "${OUT}" = "ok" ] && ok "a SELinux label (trailing dot) is no ACL: the directory is left alone" || fail "he_host_opt_default with a SELinux label: $(printf '%s' "${OUT}" | tr '\n' '|')"
OUT="$(opt_default "drwxr-x--- 0 0" "drwxr-x--- 0 0" 1)"
[ "${OUT}" = "ok" ] && ok "a 0750 root directory is accepted as the installer accepts it" || fail "he_host_opt_default with 0750: $(printf '%s' "${OUT}" | tr '\n' '|')"
t_opt_phys() { mkdir -p "${W}/optreal"; ln -sfn optreal "${W}/optlink"; [ "$(in_lib -- he_phys_dir "${W}/optlink")" = "$(cd -P "${W}/optreal" && pwd -P)" ]; }
expect_ok "he_phys_dir resolves a link to the directory that the installer reads" t_opt_phys

# ---- the throwaway CA and the https file server -----------------------------------------------------------------------------------
mode_of() { case "$(uname -s)" in Darwin) stat -f %Lp "$1" ;; *) stat -c %a "$1" ;; esac; }
if openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -keyout /dev/null -out /dev/null -days 1 -subj /CN=t -addext basicConstraints=critical,CA:TRUE >/dev/null 2>&1; then
  T="${W}/tls"
  t_ca() { bash -c ". '${LIB}'; he_ca_create '${T}'"; }
  expect_ok "he_ca_create makes a CA and a server certificate" t_ca
  [ "$(mode_of "${T}/ca.key")" = 600 ] && [ "$(mode_of "${T}/server.key")" = 600 ] && ok "... the keys are 0600" || fail "the keys are not 0600"
  [ "$(ls "${T}" | tr '\n' ' ')" = "ca.key ca.pem server.key server.pem " ] && ok "... and nothing else is left in the directory" || fail "unexpected files in the CA directory: $(ls "${T}" | tr '\n' ' ')"
  openssl verify -CAfile "${T}/ca.pem" "${T}/server.pem" >/dev/null 2>&1 && ok "... the server certificate is signed by the CA" || fail "the chain does not verify"
  TXT="$(openssl x509 -in "${T}/server.pem" -noout -text)"
  case "${TXT}" in *"IP Address:127.0.0.1"*) ok "... valid for 127.0.0.1" ;; *) fail "SAN 127.0.0.1 missing: $(printf '%s' "${TXT}" | grep -A1 'Alternative')" ;; esac
  case "${TXT}" in *"DNS:localhost"*) ok "... valid for localhost" ;; *) fail "SAN localhost missing" ;; esac
  case "${TXT}" in *"CA:FALSE"*) ok "... and it is not a CA" ;; *) fail "the server certificate may sign certificates" ;; esac
  CATXT="$(openssl x509 -in "${T}/ca.pem" -noout -text)"
  case "${CATXT}" in *"CA:TRUE, pathlen:0"*) ok "... the CA may sign leaf certificates only (pathlen 0)" ;; *) fail "the CA constraints are wrong: $(printf '%s' "${CATXT}" | grep -A1 'Basic')" ;; esac
  if openssl x509 -in "${T}/server.pem" -noout -checkend $((3 * 86400)) >/dev/null 2>&1; then fail "the server certificate lives longer than three days"; else ok "... valid for days, not for years (two days)"; fi
  t_ca2() { bash -c ". '${LIB}'; he_ca_create '${W}/tls-other'"; }
  expect_ok "a second CA for the negative case" t_ca2

  # the https file server, started by he_https_start as the scenarios do
  DOC="${W}/docroot"
  mkdir -p "${DOC}/v1" "${W}/outside"
  printf 'the file\n' > "${DOC}/v1/file.txt"
  printf 'outside\n' > "${W}/outside/secret.txt"
  PORT="$(python3 -I -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])')"
  cat > "${W}/serve-check.sh" <<'CHECK'
#!/usr/bin/env bash
# arguments: library, CA directory, other CA directory, document root, port
set -uo pipefail
. "$1"
he_init serve
HE_TLS="$2"
he_https_start m "$4" "$5" || { echo "start failed"; exit 1; }
url="https://127.0.0.1:$5"
code() { curl -sS --cacert "$2/ca.pem" -o /dev/null -w '%{http_code}' "$@" 2>/dev/null; }
echo "file $(curl -sS --cacert "$2/ca.pem" -o /dev/null -w '%{http_code}' "${url}/v1/file.txt")"
echo "body $(curl -sS --cacert "$2/ca.pem" "${url}/v1/file.txt")"
echo "head $(curl -sS --cacert "$2/ca.pem" -I -o /dev/null -w '%{http_code}' "${url}/v1/file.txt")"
echo "listing $(curl -sS --cacert "$2/ca.pem" -o /dev/null -w '%{http_code}' "${url}/v1/")"
echo "root $(curl -sS --cacert "$2/ca.pem" -o /dev/null -w '%{http_code}' "${url}/")"
echo "traversal $(curl -sS --cacert "$2/ca.pem" --path-as-is -o /dev/null -w '%{http_code}' "${url}/../outside/secret.txt")"
echo "encoded $(curl -sS --cacert "$2/ca.pem" --path-as-is -o /dev/null -w '%{http_code}' "${url}/%2e%2e/outside/secret.txt")"
echo "post $(curl -sS --cacert "$2/ca.pem" -X POST -o /dev/null -w '%{http_code}' "${url}/v1/file.txt")"
echo "put $(curl -sS --cacert "$2/ca.pem" -X PUT -d x -o /dev/null -w '%{http_code}' "${url}/v1/file.txt")"
echo "query $(curl -sS --cacert "$2/ca.pem" -o /dev/null -w '%{http_code}' "${url}/v1/file.txt?token=abc")"
echo "localhost $(curl -sS --cacert "$2/ca.pem" -o /dev/null -w '%{http_code}' "https://localhost:$5/v1/file.txt")"
curl -sS --cacert "$3/ca.pem" -o /dev/null "${url}/v1/file.txt" 2>/dev/null; echo "otherca $?"
curl -sS -o /dev/null "${url}/v1/file.txt" 2>/dev/null; echo "systemca $?"
he_stop_tracked
CHECK
  OUT="$(bash "${W}/serve-check.sh" "${LIB}" "${T}" "${W}/tls-other" "${DOC}" "${PORT}" 2>&1)"
  want_line() { printf '%s\n' "${OUT}" | grep -qx "$1" && ok "https server: $2" || fail "https server: $2 (output: $(printf '%s' "${OUT}" | tr '\n' ' ' | cut -c1-500))"; }
  want_line "file 200" "a file is served over TLS with the throwaway CA"
  want_line "body the file" "... with its content"
  want_line "head 200" "... HEAD works"
  want_line "listing 404" "a directory has no listing"
  want_line "root 404" "the root has no listing"
  want_line "traversal 404" "a path above the document root is not served"
  want_line "encoded 404" "... also in an encoded form"
  want_line "post 405" "POST is refused"
  want_line "put 405" "PUT is refused"
  want_line "query 200" "a query string does not matter"
  want_line "localhost 200" "the certificate is valid for localhost"
  # curl exits with 60 (the certificate does not verify) or, with the TLS stack of macOS and a certificate made by OpenSSL 4, with 35
  # (the handshake failed); the same server with the right CA answers 200 above, so either code shows that the other CA is refused
  printf '%s\n' "${OUT}" | grep -qxE 'otherca (35|60)' && ok "https server: another CA does not verify the certificate" \
    || fail "https server: another CA does not verify the certificate (output: $(printf '%s' "${OUT}" | tr '\n' ' ' | cut -c1-500))"
  printf '%s\n' "${OUT}" | grep -qx 'systemca 0' && fail "the system trust store accepted the throwaway CA" || ok "the throwaway CA is not trusted by the system, only by the process that is given it"
  LOGF="${HOST_E2E_DIR}/serve/m.log"
  if grep -q 'token=abc' "${LOGF}"; then fail "the request log keeps a query string"; else ok "the request log has no query string"; fi
  grep -q '"GET /v1/file.txt HTTP/1.1" 200' "${LOGF}" && ok "the request log names the request and the status" || fail "request log: $(tail -n 3 "${LOGF}")"
  t_bind() { python3 -I "${HE}/httpsd.py" --directory "${DOC}" --port "${PORT}" --cert "${T}/server.pem" --key "${T}/server.key" --bind 192.0.2.1; }
  expect_fail "the file server refuses a bind address that is not loopback" "must be a loopback IPv4 address" t_bind
  if pgrep -f "httpsd.py --directory ${DOC}" >/dev/null 2>&1; then fail "the file server is still running after he_stop_tracked"; else ok "he_stop_tracked stopped the file server"; fi
else
  ok "SKIP: this openssl cannot make the throwaway CA (it needs -addext); the CA and https server cases are skipped"
fi

# ---- the GitOps fixture, the versions, the template of the updater ----------------------------------------------------------------
BIN="${W}/bin"
if have go; then
  mkdir -p "${BIN}"
  if ( cd "${ROOT}" && go build -o "${BIN}/myrctl" ./cmd/myrctl && go build -o "${BIN}/myriarch-updater" ./cmd/myriarch-updater ) >"${W}/go-build.log" 2>&1; then
    t_fixture() { "${BIN}/myrctl" validate --strict --components "${ROOT}/examples/sim/components-otelcol-contrib-0.166.0.json" "${HE}/gitops"; }
    expect_ok "the GitOps fixture of the host test passes myrctl validate --strict" t_fixture
    # the template with shorter waits is still a configuration the updater accepts
    TPL="$(bash -c ". '${LIB}'; HE_DIR='${W}/tpl'; HE_DEPLOY='${ROOT}/deploy'; mkdir -p '${W}/tpl'; he_prepare_templates")"
    UY="${TPL}/updater/linux/updater.yaml"
    [ "$(grep -c '^  healthTimeout: 40s$' "${UY}")" = 1 ] && [ "$(grep -c '^  healthInterval: 2s$' "${UY}")" = 1 ] && [ "$(grep -c '^  failedRetryBackoff: 15s$' "${UY}")" = 1 ] \
      && ok "the updater template of the test waits less, each key once" || fail "the tuned template is wrong: $(grep -n 'health\|Backoff' "${UY}")"
    diff -r "${ROOT}/deploy/supervisor" "${TPL}/supervisor" >/dev/null && diff -r "${ROOT}/deploy/systemd" "${TPL}/systemd" >/dev/null \
      && [ "$(diff "${ROOT}/deploy/updater/linux/updater.yaml" "${UY}" | grep -c '^[<>]')" -le 6 ] \
      && ok "... and nothing else differs from the templates of the checkout" || fail "the template copy differs from the checkout in more than the three keys"
    sed -e 's|@@OPAMP_ENDPOINT@@|wss://127.0.0.1:18443/v1/opamp|' -e '/@@CA_FILE@@/d' -e '/@@TRUSTED_ROOT_FILE@@/d' "${UY}" > "${W}/updater-rendered.yaml"
    t_loads() { "${BIN}/myriarch-updater" status --config "${W}/updater-rendered.yaml"; }
    expect_ok "... and it loads in the updater (strict configuration, no duplicate key)" t_loads
    rm -rf "${W}/tpl"
  else
    fail "go build of myrctl and myriarch-updater failed: $(tail -n 5 "${W}/go-build.log")"
  fi
else
  ok "SKIP: go is not installed; the fixture and the template are not checked"
fi
NEW="$(bash -c ". '${LIB}'; echo \${HE_VERSION_NEW}")"; OLD="$(bash -c ". '${LIB}'; echo \${HE_VERSION_OLD}")"
[ "${NEW}" = "$(sed -n 's/^OTELCOL_VERSION=//p' "${ROOT}/ci/versions.env")" ] && ok "the new version of the test is OTELCOL_VERSION of ci/versions.env (${NEW})" || fail "HE_VERSION_NEW ${NEW} differs from OTELCOL_VERSION"
grep -q "versionRange: \">=${OLD}, <=${NEW}\"" "${HE}/gitops/fleets/host-e2e.yaml" && grep -q "^    version: ${OLD} " "${HE}/gitops/fleets/host-e2e.yaml" \
  && ok "the frame and the Git target of the fixture fleet are the two versions of the test" || fail "the fleet of the fixture does not match ${OLD} and ${NEW}"
[ -d "${ROOT}/internal/release/testdata/fixtures" ] && [ -f "${ROOT}/examples/sim/components-otelcol-contrib-${NEW}.json" ] && ok "the release fixtures and the component list for ${NEW} exist" || fail "release fixtures or component list for ${NEW} are missing"
# The tracker does not know a version that the recording lacks, and the install plan refuses it (412): releases.json holds the contrib
# and the supervisor release of both versions of the test.
RELEASES_JSON="${ROOT}/internal/release/testdata/fixtures/github/repos/open-telemetry/opentelemetry-collector-releases/releases.json"
t_release_tags() {
  python3 - "$1" "${OLD}" "${NEW}" <<'PY'
import json, sys
path, old, new = sys.argv[1:4]
have = {r["tag_name"] for r in json.load(open(path))}
want = [f"v{old}", f"v{new}", f"cmd/opampsupervisor/v{old}", f"cmd/opampsupervisor/v{new}"]
missing = [t for t in want if t not in have]
if missing:
    print("releases.json lacks the tags: " + ", ".join(missing))
    sys.exit(1)
PY
}
expect_ok "the release fixtures hold the contrib and supervisor releases of ${OLD} and ${NEW}" t_release_tags "${RELEASES_JSON}"
python3 - "${RELEASES_JSON}" "${W}/releases-without-supervisor-new.json" "cmd/opampsupervisor/v${NEW}" <<'PY'
import json, sys
src, dst, drop = sys.argv[1:4]
json.dump([r for r in json.load(open(src)) if r["tag_name"] != drop], open(dst, "w"))
PY
expect_fail "a releases.json without a tag of the test fails the fixture check" "releases.json lacks the tags: cmd/opampsupervisor/v${NEW}" t_release_tags "${W}/releases-without-supervisor-new.json"

# ---- the scripts and the workflow agree --------------------------------------------------------------------------------------------
grep -q 'COMPONENTS="contrib supervisor"' "${LIB}" && grep -q 'VERIFIER_BIN=' "${LIB}" && ok "the mirror is built with the supervisor and the updater of this checkout" || fail "he_mirror_build does not pass COMPONENTS and VERIFIER_BIN"
[ -x "${HE}/linux.sh" ] && [ -x "${HE}/httpsd.py" ] && ok "linux.sh and httpsd.py are executable" || fail "a script of scripts/host-e2e is not executable"

# ---- the Windows test: fixture, versions, parse, helpers and guard --------------------------------------------------------------------
# scripts/host-e2e/windows.ps1 runs on a Windows runner of GitHub Actions only. What needs no Windows host is checked here: the fleet of its
# GitOps fixture with the blueprint and the policies it borrows, the two versions, the parse of both PowerShell files, the helpers
# (ci/tests/host-e2e-windows.ps1, in PowerShell 7) and the guard.
WIN="${HE}/windows.ps1"
[ -f "${WIN}" ] && [ -f "${HE}/killer.ps1" ] && [ -f "${HE}/gitops-windows/fleets/windows-hosts.yaml" ] && ok "windows.ps1, killer.ps1 and the Windows fleet exist" || fail "a file of the Windows host test is missing"
WFLEET="${HE}/gitops-windows/fleets/windows-hosts.yaml"
grep -q "versionRange: \">=${OLD}, <=${NEW}\"" "${WFLEET}" && grep -q "^    version: ${OLD} " "${WFLEET}" \
  && ok "the frame and the Git target of the Windows fleet are the two versions of the test" || fail "the Windows fleet does not match ${OLD} and ${NEW}"
[ "$(sed -n "s/^\$script:VersionOld = '\(.*\)'\$/\1/p" "${WIN}")" = "${OLD}" ] && [ "$(sed -n "s/^\$script:VersionNew = '\(.*\)'\$/\1/p" "${WIN}")" = "${NEW}" ] \
  && ok "windows.ps1 uses the same two versions as lib.sh" || fail "windows.ps1 and lib.sh name other versions"
grep -q '^  name: windows-hosts$' "${WFLEET}" && ok "the Windows fleet is called windows-hosts" || fail "the Windows fleet is not called windows-hosts"
if [ -x "${BIN}/myrctl" ]; then
  mkdir -p "${W}/wfixture"
  cp -R "${HE}/gitops/blueprints" "${HE}/gitops/policies" "${W}/wfixture/"
  cp -R "${HE}/gitops-windows/fleets" "${W}/wfixture/"
  t_wfixture() { "${BIN}/myrctl" validate --strict --components "${ROOT}/examples/sim/components-otelcol-contrib-0.166.0.json" "${W}/wfixture"; }
  expect_ok "the GitOps fixture of the Windows host test passes myrctl validate --strict" t_wfixture
fi
if have pwsh; then
  cat > "${W}/parse.ps1" <<'EOF_PS'
$bad = 0
foreach ($f in ($env:PARSE_FILES -split '\|')) {
  $e = $null; $t = $null
  [void][System.Management.Automation.Language.Parser]::ParseFile($f, [ref]$t, [ref]$e)
  if ($e.Count) { $e | ForEach-Object { "${f}: $_" }; $bad++ }
}
exit $bad
EOF_PS
  t_parse() { PARSE_FILES="${WIN}|${HE}/killer.ps1|${CI_DIR}/tests/host-e2e-windows.ps1" pwsh -NoProfile -NonInteractive -File "${W}/parse.ps1"; }
  expect_ok "windows.ps1, killer.ps1 and the test of the helpers parse" t_parse
  t_helpers() { pwsh -NoProfile -NonInteractive -File "${CI_DIR}/tests/host-e2e-windows.ps1" -Script "${WIN}" -Work "${W}/winwork" 2>&1; }
  HRC=0; HOUT="$(t_helpers)" || HRC=$?
  printf '%s\n' "${HOUT}" | sed -n 's/^ok /ok    windows: /p'
  # the loop reads from a process substitution, not a pipe: fail must count in this shell
  while IFS= read -r line; do fail "windows: ${line#FAIL }"; done < <(printf '%s\n' "${HOUT}" | grep '^FAIL ' || true)
  PASS=$((PASS + $(printf '%s\n' "${HOUT}" | grep -c '^ok ' || true)))
  if [ "${HRC}" -ne 0 ]; then fail "the test of the helpers of windows.ps1 exited ${HRC}: $(printf '%s\n' "${HOUT}" | tail -n 5)"; fi
  if ! printf '%s\n' "${HOUT}" | grep -q '^END helpers$'; then fail "the test of the helpers of windows.ps1 did not run to its last line"; fi
else
  echo "  note  pwsh not found: the parse check, the helpers and the guard of windows.ps1 are skipped (ci/install-tools.sh pwsh)"
  if [ "${CI:-}" = true ]; then fail "pwsh is required in CI for the tests of windows.ps1"; fi
fi

# ---- the start page (first-host.sh runs the code blocks of docs/getting-started/first-host.md unchanged) --------------------------
FHPAGE="${ROOT}/docs/getting-started/first-host.md"
FHSCRIPT="${HE}/first-host.sh"
cat > "${W}/page.md" <<'EOF_MD'
Text.

```bash
unmarked block
```

<!-- first-host: one -->
Some text between the marker and the block.

```bash
echo one
echo two
```

<!-- first-host: two -->
```bash
echo "${TWO}"
```

<!-- first-host: empty -->
No block follows.
EOF_MD
# shellcheck disable=SC1090  # LIB is scripts/host-e2e/lib.sh
t_block() { ( . "${LIB}"; he_page_block "$1" "$2" ); }
[ "$(t_block "${W}/page.md" one)" = "$(printf 'echo one\necho two')" ] && ok "he_page_block takes the block after the marker, with its text between, and no other" || fail "he_page_block one"
[ "$(t_block "${W}/page.md" two)" = 'echo "${TWO}"' ] && ok "he_page_block takes a block that follows the marker at once" || fail "he_page_block two"
t_nomarker() { t_block "${W}/page.md" empty || { echo "no block"; return 1; }; }
expect_fail "he_page_block fails for a marker without a block" "no block" t_nomarker
t_noname() { t_block "${W}/page.md" missing || { echo "no marker"; return 1; }; }
expect_fail "he_page_block fails for a name without a marker" "no marker" t_noname
FH_LIST="$(sed -n 's/^FH_BLOCKS="\(.*\)"$/\1/p' "${FHSCRIPT}")"
[ -n "${FH_LIST}" ] && ok "first-host.sh lists the blocks of the page that it runs" || fail "first-host.sh has no FH_BLOCKS"
FH_MARKERS="$(sed -n 's/^<!-- first-host: \([a-z-]*\) -->$/\1/p' "${FHPAGE}" | tr '\n' ' ' | sed 's/ $//')"
[ "${FH_MARKERS}" = "${FH_LIST}" ] && ok "the markers of the page are the blocks of the script, in the same order" || fail "markers '${FH_MARKERS}' differ from FH_BLOCKS '${FH_LIST}'"
t_blocks_nonempty() { local n; for n in ${FH_LIST}; do [ -n "$(t_block "${FHPAGE}" "${n}")" ] || { echo "empty: ${n}"; return 1; }; done; }
expect_ok "every marked block of the page has code" t_blocks_nonempty
# the blocks use only the variables of the table of the page (and what a block assigns itself)
t_variables() {
  local n v used documented own
  documented="$(sed -n 's/^| \(`[A-Z_`, ]*`\) |.*/\1/p' "${FHPAGE}" | grep -o '[A-Z][A-Z_]*' | sort -u)"
  for n in ${FH_LIST}; do
    own="$(t_block "${FHPAGE}" "${n}" | sed -n 's/^\([A-Z][A-Z_]*\)=.*/\1/p')"
    used="$(t_block "${FHPAGE}" "${n}" | grep -o '\${[A-Z][A-Z_]*' | tr -d '${' | sort -u)"
    for v in ${used}; do
      printf '%s\n%s\n' "${documented}" "${own}" | grep -qx "${v}" || { echo "${n}: ${v} is not a variable of the page"; return 1; }
    done
  done
}
expect_ok "the blocks use only the variables that the page documents" t_variables
for v in MYRIARCH_VERSION MYRIARCH_HOST MYRIARCH_ADMIN_PASSWORD GITOPS_URL GITOPS_BRANCH GITOPS_PATH; do
  grep -q "${v}=" "${FHSCRIPT}" && grep -q "\`${v}\`" "${FHPAGE}" && ok "${v} is set by first-host.sh and documented on the page" || fail "${v} is not in both first-host.sh and the page"
done
# the image user 65532 enters secrets through the bind mount, so the directory needs the mode that the page gives it
# (mkdir under the usual umask 022); under umask 077 it would be 0700 and the server could not read its secret files
grep -qE '^ +\( umask 022; mkdir -p "\$\{FH_DIR\}/secrets" \)$' "${FHSCRIPT}" \
  && ok "first-host.sh makes the secrets directory under umask 022, as the page does" \
  || fail "first-host.sh does not make \${FH_DIR}/secrets under umask 022"


# ---- registered secret files, and the functions that the scenarios call ---------------------------------------------------------------
mkdir -p "${UP}"; printf 'pw-%s\n' "0123456789abcdef" > "${HOST_E2E_DIR}/extra-secret"; cp "${HOST_E2E_DIR}/extra-secret" "${UP}/copy.txt"
assert_extra() { bash -c ". '${LIB}'; HE_DIR='${HOST_E2E_DIR}/manual'; HE_SECRET_FILES='${HOST_E2E_DIR}/extra-secret'; he_assert_no_secrets '${UP}'"; }
expect_fail "a copy of a registered secret file in the upload directory is found" "secret was found in the upload directory" assert_extra
[ ! -e "${UP}" ] && ok "... and the upload directory is gone" || fail "the upload directory is still there after a registered secret"
mkdir -p "${UP}"; printf 'clean\n' > "${UP}/clean.txt"
expect_ok "a registered secret file that is not in the directory passes" assert_extra
# every he_ and fh_ function that first-host.sh or linux.sh calls is defined in lib.sh or in the script itself
t_functions_defined() {
  local script called name rc=0
  for script in "${FHSCRIPT}" "$(dirname "${LIB}")/linux.sh"; do
    called="$(grep -o '\b\(he\|fh\)_[a-z_0-9]*' "${script}" | sort -u)"
    for name in ${called}; do
      grep -qE "^${name}\(\)|^function ${name}\b" "${LIB}" "${script}" || { echo "${script##*/}: ${name} is not defined in lib.sh or in the script"; rc=1; }
    done
  done
  return "${rc}"
}
expect_ok "every he_ and fh_ function that first-host.sh and linux.sh call is defined" t_functions_defined

# ---- the scenario upgrade: the cold cache of the server, the paths of the installer -------------------------------------------------
# he_api is replaced by canned answers: a list of artifacts of two platforms and a ready and a pending record; he_wait_for runs once.
CACHE_STUB='
  he_api() {
    case "$1 $2" in
      "GET /artifacts?"*|"GET /agents/"*) cat "${FAKE_ARTIFACTS}" ;;
      "POST /artifacts/actions/prefetch") printf "%s" "$3" > "${HE_DIR}/prefetch-body.json"; echo "{\"items\":[]}" ;;
    esac
  }
  he_curl() { cat "${FAKE_METRICS:-/dev/null}"; }
  he_wait_for() { shift; "$@"; }'
SHA_A="$(printf 'a%.0s' $(seq 1 64))"
SHA_B="$(printf 'b%.0s' $(seq 1 64))"
printf '{"items":[{"os":"linux","arch":"arm64","status":"ready","sha256":"%s"},{"os":"linux","arch":"amd64","status":"ready","sha256":"%s"}]}\n' "${SHA_B}" "${SHA_A}" > "${W}/artifacts-ready.json"
printf '{"items":[]}\n' > "${W}/artifacts-none.json"
cache_run() { # artifacts-file body...: runs the body in a shell with the library, the stand-ins above and a scratch HE_DIR
  local list="$1"; shift
  rm -rf "${W}/cachedir"; mkdir -p "${W}/cachedir/api" "${W}/cachedir/data/artifacts/sha256"
  FAKE_ARTIFACTS="${list}" bash -c '. "$1"; shift; HE_DIR="$1"; shift; HE_RESULTS="${HE_DIR}/results.txt"; : > "${HE_RESULTS}"; he_arch() { echo amd64; }
    '"${CACHE_STUB}"'
    eval "$1"; echo "passed=${HE_PASSED} failed=${HE_FAILED}"' _ "${LIB}" "${W}/cachedir" "$@" 2>/dev/null
}
OUT="$(cache_run "${W}/artifacts-ready.json" 'he_artifact_sha 0.162.0')"
[ "$(printf '%s' "${OUT}" | head -n 1)" = "${SHA_A}" ] && ok "he_artifact_sha reads the SHA-256 of the archive of this platform" || fail "he_artifact_sha: ${OUT}"
OUT="$(cache_run "${W}/artifacts-none.json" 'he_artifact_sha 0.162.0; he_artifact_ready 0.162.0 && echo ready || echo not-ready')"
[ "$(printf '%s' "${OUT}" | head -n 1)" = "not-ready" ] && ok "without a ready record nothing is ready" || fail "he_artifact_ready: ${OUT}"
OUT="$(cache_run "${W}/artifacts-ready.json" 'printf x > "$(he_artifact_cache_path "'"${SHA_A}"'")"; he_cold_cache 0.162.0; echo "sha=${HE_COLD_SHA} file=$([ -e "$(he_artifact_cache_path "'"${SHA_A}"'")" ] && echo yes || echo no)"; cat "${HE_DIR}/prefetch-body.json"')"
case "${OUT}" in
  *"sha=${SHA_A} file=no"*"passed=2 failed=0"*) ok "he_cold_cache removes the cached file, keeps the record and reports its SHA-256" ;;
  *) fail "he_cold_cache: $(printf '%s' "${OUT}" | tr '\n' '|')" ;;
esac
case "${OUT}" in *'"distribution":"otelcol-contrib"'*'"platforms":["linux/amd64"]'*) ok "... after a prefetch for the platform of this machine" ;; *) fail "the prefetch body: ${OUT}" ;; esac
case "${OUT}" in *"passed=2 failed=0"*) ok "... with the file in the cache before and gone after as evidence" ;; *) fail "he_cold_cache results: ${OUT}" ;; esac
OUT="$(cache_run "${W}/artifacts-none.json" 'he_wait_for() { return 1; }; he_cold_cache 0.162.0 || echo returned-1')"
case "${OUT}" in *"returned-1"*"failed=1"*) ok "an archive that never becomes ready fails the step" ;; *) fail "he_cold_cache without a record: $(printf '%s' "${OUT}" | tr '\n' '|')" ;; esac
OUT="$(cache_run "${W}/artifacts-ready.json" 'printf same > "$(he_artifact_cache_path "'"${SHA_A}"'")"; he_cold_cache_refilled "'"${SHA_A}"'"')"
case "${OUT}" in *"failed=1"*) ok "a refilled file whose content is not the pinned one fails" ;; *) fail "he_cold_cache_refilled with other content: ${OUT}" ;; esac
OUT="$(cache_run "${W}/artifacts-ready.json" 'he_cold_cache_refilled "'"${SHA_A}"'"')"
case "${OUT}" in *"failed=1"*) ok "a file that did not come back fails" ;; *) fail "he_cold_cache_refilled without a file: ${OUT}" ;; esac
printf 'same' > "${W}/refill-content"
WANT_SHA="$(bash -c ". '${LIB}'; he_sha256 '${W}/refill-content'")"
OUT="$(cache_run "${W}/artifacts-ready.json" 'printf same > "$(he_artifact_cache_path "'"${WANT_SHA}"'")"; he_cold_cache_refilled "'"${WANT_SHA}"'"')"
case "${OUT}" in *"passed=1 failed=0"*) ok "a refilled file with the pinned content passes" ;; *) fail "he_cold_cache_refilled with the right content: ${OUT}" ;; esac
# The metric of the cold serve: the sum over the outcomes, taken before and after the download of the removed file.
printf '# HELP myriarch_artifact_cold_serves_total x\nmyriarch_artifact_cold_serves_total{outcome="served"} 2\nmyriarch_artifact_cold_serves_total{outcome="deferred"} 1\nmyriarch_other_total 9\n' > "${W}/metrics-3"
printf 'myriarch_artifact_cold_serves_total{outcome="served"} 3\nmyriarch_artifact_cold_serves_total{outcome="deferred"} 1\n' > "${W}/metrics-4"
OUT="$(cache_run "${W}/artifacts-ready.json" 'FAKE_METRICS="'"${W}"'/metrics-3"; he_cold_serves; FAKE_METRICS=/dev/null; he_cold_serves')"
[ "$(printf '%s' "${OUT}" | head -n 2 | tr '\n' ' ')" = "3 0 " ] && ok "he_cold_serves sums the outcomes of the metric and reads 0 without a sample" || fail "he_cold_serves: ${OUT}"
OUT="$(cache_run "${W}/artifacts-ready.json" 'FAKE_METRICS="'"${W}"'/metrics-3"; HE_COLD_SERVES_BEFORE=3; FAKE_METRICS="'"${W}"'/metrics-4"; he_cold_serve_counted')"
case "${OUT}" in *"passed=1 failed=0"*) ok "a cold serve after the removal of the file passes" ;; *) fail "he_cold_serve_counted with a new cold serve: ${OUT}" ;; esac
OUT="$(cache_run "${W}/artifacts-ready.json" 'FAKE_METRICS="'"${W}"'/metrics-3"; HE_COLD_SERVES_BEFORE=3; he_cold_serve_counted')"
case "${OUT}" in *"passed=0 failed=1"*) ok "no new cold serve (the warm job refilled the file first) fails the step" ;; *) fail "he_cold_serve_counted without a new cold serve: ${OUT}" ;; esac
t_upgrade_order() { # the cold cache comes before the old updater updates, and the new bundle comes after both
  local b cold upd bundle clear
  b="$(body_of "${HE}/linux.sh" scenario_upgrade)"
  cold="$(printf '%s\n' "${b}" | grep -n 'he_cold_cache "' | head -n 1 | cut -d: -f1)"
  upd="$(printf '%s\n' "${b}" | grep -n 'he_update_with_rollback' | head -n 1 | cut -d: -f1)"
  bundle="$(printf '%s\n' "${b}" | grep -n 'he_bundle_prepare' | head -n 1 | cut -d: -f1)"
  clear="$(printf '%s\n' "${b}" | grep -n 'actions/clear-version-selection' | head -n 1 | cut -d: -f1)"
  [ -n "${cold}" ] && [ -n "${upd}" ] && [ -n "${bundle}" ] && [ -n "${clear}" ] && [ "${cold}" -lt "${upd}" ] && [ "${upd}" -lt "${bundle}" ] && [ "${bundle}" -lt "${clear}" ]
}
expect_ok "the scenario upgrade empties the cache, updates through the old updater, upgrades the host, then steps back" t_upgrade_order
t_paths() {
  bash -c '. "$1"; HE_INSTALL_ROOT=/srv/x; HE_CONFIG_DIR=/srv/etc
    [ "$(he_collector_current)" = /srv/x/collector/current ] && [ "$(he_collector_version_dir 1.2.3)" = /srv/x/collector/versions/1.2.3 ] \
      && [ "$(he_updater_installed_binary)" = "/srv/x/updater/$(he_brand UpdaterBinary)" ] && [ "$(he_updater_config_file)" = /srv/etc/updater.yaml ] \
      && [ "$(he_updater_unit)" = "$(he_brand UpdaterServiceName)" ] && [ -n "$(he_updater_unit)" ]' _ "${LIB}"
}
expect_ok "the path helpers derive from HE_INSTALL_ROOT, HE_CONFIG_DIR and internal/brand" t_paths
t_paths_default() { bash -c '. "$1"; [ "$(he_collector_current)" = /opt/myriarch/collector/current ] && [ "$(he_updater_config_file)" = /etc/myriarch/updater.yaml ]' _ "${LIB}"; }
expect_ok "... and default to the directories of the installer" t_paths_default

# ---- the backlog helpers: tag against the pin, SHA-256 of a stream, members of a bundle, the tuned keys, the step numbers ---------------
t_tag_not_newer() {
  local t rc=0
  for t in v0.4.1 v0.4.1-rc.1 v0.4.0 v0.3.9 v0.4.0-rc.2; do in_lib -- he_tag_not_newer "${t}" 0.4.1 || { echo "${t} is not newer than 0.4.1"; rc=1; }; done
  for t in v0.4.2 v0.5.0 v0.5.0-rc.1 v0.10.0 v1.0.0 ""; do ! in_lib -- he_tag_not_newer "${t}" 0.4.1 || { echo "'${t}' is newer than 0.4.1"; rc=1; }; done
  return "${rc}"
}
expect_ok "he_tag_not_newer: the pin, its pre-release and older tags are not newer; newer tags, their pre-releases and an empty tag are" t_tag_not_newer
t_upgrade_skip() { # a tag that is not newer than the pin: SKIP with the reason, status 0, nothing started
  local pin
  pin="$(sed -n 's/^UPGRADE_PREVIOUS_VERSION=//p' "${ROOT}/hack/kind/versions.env")"
  rm -rf "${W}/skipdir"; mkdir -p "${W}/skipdir"
  body_of "${HE}/linux.sh" scenario_upgrade > "${W}/skipdir/scenario.sh"
  HOST_E2E_RELEASE_TAG="v${pin}" bash -c '. "$1"; HE_DIR="$2"; HE_RESULTS="$2/results.txt"; : > "${HE_RESULTS}"
    he_bundle_fetch_release() { echo "downloaded"; return 1; }
    he_server_start() { echo "server started"; return 1; }
    . "$3"; scenario_upgrade; echo "rc=$? skipped=${HE_SKIPPED} failed=${HE_FAILED}"' _ "${LIB}" "${W}/skipdir" "${W}/skipdir/scenario.sh" 2>&1
}
OUT="$(t_upgrade_skip)"
case "${OUT}" in *"rc=0 skipped=1 failed=0"*) ok "the scenario upgrade skips a release tag that is not newer than the pin, with status 0" ;; *) fail "upgrade skip: $(printf '%s' "${OUT}" | tr '\n' '|')" ;; esac
case "${OUT}" in *"not newer than the previous release"*"nothing to upgrade"*) ok "... and says why" ;; *) fail "the skip has no reason: ${OUT}" ;; esac
case "${OUT}" in *downloaded*|*"server started"*) fail "the skipped scenario went on: ${OUT}" ;; *) ok "... before it downloads or starts anything" ;; esac
printf 'stdin content\n' > "${W}/sha-input"
WANT="$(python3 -I -c 'import hashlib,sys; print(hashlib.sha256(open(sys.argv[1],"rb").read()).hexdigest())' "${W}/sha-input")"
[ "$(in_lib -- he_sha256 "${W}/sha-input")" = "${WANT}" ] && ok "he_sha256 hashes a file" || fail "he_sha256 of a file"
[ "$(bash -c ". '${LIB}'; he_sha256 < '${W}/sha-input'")" = "${WANT}" ] && ok "he_sha256 hashes standard input when no file is given" || fail "he_sha256 of standard input"
# a bundle in both layouts: the updater at the top (the release archive) and below ./ (he_bundle_build)
mkdir -p "${W}/bundle/top/deploy/updater/linux" "${W}/bundle/dot/deploy/updater/linux"
UPD_NAME="$(bash -c ". '${LIB}'; he_brand UpdaterBinary")"
printf 'update:\n  healthTimeout: 120s\n' > "${W}/bundle/top/deploy/updater/linux/updater.yaml"
cp "${W}/bundle/top/deploy/updater/linux/updater.yaml" "${W}/bundle/dot/deploy/updater/linux/updater.yaml"
printf 'binary bytes\n' > "${W}/bundle/top/${UPD_NAME}"; cp "${W}/bundle/top/${UPD_NAME}" "${W}/bundle/dot/${UPD_NAME}"
tar -C "${W}/bundle/top" -czf "${W}/bundle-top.tar.gz" "${UPD_NAME}" deploy
tar -C "${W}/bundle/dot" -czf "${W}/bundle-dot.tar.gz" .
WANT="$(python3 -I -c 'import hashlib,sys; print(hashlib.sha256(open(sys.argv[1],"rb").read()).hexdigest())' "${W}/bundle/top/${UPD_NAME}")"
for b in top dot; do
  [ "$(in_lib -- he_bundle_updater_sha256 "${W}/bundle-${b}.tar.gz")" = "${WANT}" ] && ok "he_bundle_updater_sha256: the updater at the ${b} of the archive" || fail "he_bundle_updater_sha256 (${b})"
  [ "$(in_lib -- he_bundle_member "${W}/bundle-${b}.tar.gz" deploy/updater/linux/updater.yaml)" = "$(cat "${W}/bundle/top/deploy/updater/linux/updater.yaml")" ] \
    && ok "he_bundle_member: a template of the archive (${b})" || fail "he_bundle_member (${b})"
done
# the tuned keys: the values come from tune-updater.py and the template, never from a literal of the scenario
t_tune_print() { [ "$(python3 -I "${HE}/tune-updater.py" --print | tr '\n' ' ')" = "healthTimeout=40s healthInterval=2s failedRetryBackoff=15s " ]; }
expect_ok "tune-updater.py --print names the keys and the shortened values and edits nothing" t_tune_print
TPLY="${ROOT}/deploy/updater/linux/updater.yaml"
cp "${TPLY}" "${W}/yaml-restored.yaml"
cp "${TPLY}" "${W}/yaml-tuned.yaml"; python3 -I "${HE}/tune-updater.py" "${W}/yaml-tuned.yaml"
cp "${TPLY}" "${W}/yaml-half.yaml"; sed -i.bak 's/^  healthTimeout: .*/  healthTimeout: 40s/' "${W}/yaml-half.yaml"; rm -f "${W}/yaml-half.yaml.bak"
cp "${TPLY}" "${W}/yaml-backoff.yaml"; python3 - "${W}/yaml-backoff.yaml" <<'EOF_PY'
import re, sys
t = open(sys.argv[1]).read()
open(sys.argv[1], "w").write(re.sub(r"^(update:[ \t]*\n)", r"\1  failedRetryBackoff: 15s\n", t, count=1, flags=re.M))
EOF_PY
[ -z "$(in_lib -- he_updater_waits_restored "${TPLY}" "${W}/yaml-restored.yaml")" ] && ok "a file that is the template passes the check of the tuned keys" || fail "the template fails the tuned-keys check"
OUT="$(in_lib -- he_updater_waits_restored "${TPLY}" "${W}/yaml-tuned.yaml")"
case "${OUT}" in *"healthTimeout is \"40s\""*"healthInterval"*"failedRetryBackoff"*) ok "a file with the shortened waits fails it, for each key" ;; *) fail "tuned file: ${OUT}" ;; esac
OUT="$(in_lib -- he_updater_waits_restored "${TPLY}" "${W}/yaml-half.yaml")"
case "${OUT}" in *"healthTimeout still has the shortened value"*) ok "... also when only one key is still shortened" ;; *) fail "half-tuned file: ${OUT}" ;; esac
OUT="$(in_lib -- he_updater_waits_restored "${TPLY}" "${W}/yaml-backoff.yaml")"
case "${OUT}" in *"failedRetryBackoff"*) ok "... and a key that the template does not have" ;; *) fail "extra key: ${OUT}" ;; esac
# the numbers of the steps: the list in the header of each scenario, the numbers that it prints, and the list of the development guide
steps_header() { # file scenario: the numbers of the list of "Scenario NAME" in the header comment
  awk -v n="$2" '$0 ~ "^[# ]*Scenario \"" n "\"" { on = 1; next } on && /^[# ]*Scenario "/ { on = 0 } on && /^[# ]+[0-9]+\. / { x = $0; sub(/^[# ]+/, "", x); sub(/\..*/, "", x); print x }' "$1"
}
steps_printed() { # file scenario-function: he_section numbers plus the two numbers that he_update_with_rollback is given
  body_of "$1" "$2" | awk '
    match($0, /he_section "[0-9]+\./) { x = substr($0, RSTART + 12, RLENGTH - 13); print x }
    /he_update_with_rollback "/ { n = split($0, a, " "); for (i = 1; i <= n; i++) if (a[i] == "\"${v_new}\"") { print a[i + 1]; print a[i + 2] } }'
}
steps_doc() { # scenario: the numbers of the list that follows "The scenario `NAME`" in the development guide
  awk -v n="$1" 'index($0, "The scenario `" n "`") == 1 { on = 1; next } on && (/^The scenario `/ || /^Nothing in the log/ || /^#### /) { on = 0 } on && /^[0-9]+\. / { x = $0; sub(/\..*/, "", x); print x }' "${ROOT}/docs/development.md"
}
t_steps() {
  local sc fn h p d rc=0
  for sc in manual one-command upgrade; do
    fn="scenario_${sc//-/_}"
    h="$(steps_header "${HE}/linux.sh" "${sc}" | sort -n | tr '\n' ' ')"
    p="$(steps_printed "${HE}/linux.sh" "${fn}" | sort -n | tr '\n' ' ')"
    d="$(steps_doc "${sc}" | sort -n | tr '\n' ' ')"
    [ -n "${h}" ] && [ "${h}" = "${p}" ] || { echo "${sc}: the header lists '${h}', the scenario prints '${p}'"; rc=1; }
    [ "${h}" = "${d}" ] || { echo "${sc}: the header lists '${h}', docs/development.md lists '${d}'"; rc=1; }
  done
  return "${rc}"
}
expect_ok "the steps of linux.sh: header, printed numbers and docs/development.md agree for each scenario" t_steps
t_steps_windows() {
  local h p
  h="$(awk '/^  Scenario "one-command"/ { on = 1; next } on && /^  The token is masked/ { on = 0 } on && /^ +[0-9]+\. / { x = $0; sub(/^ +/, "", x); sub(/\..*/, "", x); print x }' "${WIN}" | sort -n | tr '\n' ' ')"
  p="$(awk '/Write-HeSection .[0-9]+\./ { x = $0; sub(/.*Write-HeSection .?/, "", x); sub(/\..*/, "", x); print x } /-N1 [0-9]+ -N2 [0-9]+/ { n = split($0, a, " "); for (i = 1; i <= n; i++) if (a[i] == "-N1" || a[i] == "-N2") { x = a[i + 1]; sub(/[^0-9].*/, "", x); print x } }' "${WIN}" | sort -n | tr '\n' ' ')"
  [ -n "${h}" ] && [ "${h}" = "${p}" ] || { echo "windows.ps1: the header lists '${h}', the scenario prints '${p}'"; return 1; }
}
expect_ok "the steps of windows.ps1: the header and the printed numbers agree" t_steps_windows

# the downloads of release assets retry every error, so that a reset connection does not fail a run
t_retry_all() {
  grep -q 'curl -fsSL --proto .=https. --tlsv1.2 --retry 3 --retry-all-errors' "${LIB}" \
    && grep -q 'curl -fsSL --retry 3 --retry-all-errors' "${ROOT}/scripts/build-mirror-image-crane.sh"
}
expect_ok "the downloads of release assets (he_bundle_fetch_release, fetch_asset) use --retry-all-errors" t_retry_all

# ---- the evidence of a failed run: notes, the error text of the package status, the diagnostics before the uninstall -----------------
OUT="$(cache_run "${W}/artifacts-none.json" 'he_note "a note" "some text"; echo "counts=${HE_PASSED}/${HE_FAILED}/${HE_SKIPPED}"; cat "${HE_RESULTS}"')"
case "${OUT}" in *"counts=0/0/0"*"NOTE|a note|some text"*) ok "he_note writes a line of the results and counts nowhere" ;; *) fail "he_note: $(printf '%s' "${OUT}" | tr '\n' '|')" ;; esac
OUT="$(cache_run "${W}/artifacts-none.json" 'he_note long "$(printf "y%.0s" $(seq 1 700))"; awk -F"|" "{print length(\$3)}" "${HE_RESULTS}"')"
[ "$(printf '%s' "${OUT}" | head -n 1)" = 600 ] && ok "a note keeps up to 600 characters" || fail "he_note length: ${OUT}"
printf '%s\n' '{"agent":{"packageStatus":{"packages":{"":{"name":"","status":"install_failed","errorMessage":"verification failed: boom"}}}}}' > "${W}/agent-failed.json"
printf '%s\n' '{"agent":{"packageStatus":{"packages":{"":{"name":"","status":"installed"}}}}}' > "${W}/agent-ok.json"
printf '%s\n' '{"agent":{}}' > "${W}/agent-none.json"
for c in "failed:status install_failed, error: verification failed: boom" "ok:status installed" "none:status none"; do
  OUT="$(cache_run "${W}/agent-${c%%:*}.json" 'he_package_note upd "package status"; grep "^NOTE|" "${HE_RESULTS}"')"
  [ "$(printf '%s' "${OUT}" | head -n 1)" = "NOTE|package status|${c#*:}" ] && ok "he_package_note: ${c%%:*}: '${c#*:}'" || fail "he_package_note (${c%%:*}): $(printf '%s' "${OUT}" | tr '\n' '|')"
done
diag_run() { # failed: he_diag_before_uninstall with stand-ins, and then he_finish_scenario
  prepare_scenario_dir
  bash -c '
    . "$1"
    HE_SCENARIO=manual; HE_DIR="$2/manual"; HE_UP="$2/upload/manual"; HE_ACTIVE=1; HE_FAILED=$3; HE_ABORTED=0
    he_sudo() { :; }
    he_fault_stop() { :; }
    he_diag() { echo "diag"; }
    he_collect_artifacts() { echo "artifacts"; }
    he_stop_tracked() { :; }
    he_host_leftovers() { :; }
    he_reset_host() { echo "reset"; }
    he_summary() { :; }
    he_diag_before_uninstall
    echo "flag=${HE_DIAG_DONE}"
    he_reset_host
    he_finish_scenario' _ "${LIB}" "${HOST_E2E_DIR}" "$1" 2>/dev/null
}
OUT="$(diag_run 1)"
[ "${OUT}" = $'diag\nartifacts\nflag=1\nreset\nartifacts\nartifacts' ] && ok "a failed check: diagnostics, artifacts, uninstall; the end of the scenario collects the artifacts again but not the diagnostics" || fail "diagnostics before the uninstall: $(printf '%s' "${OUT}" | tr '\n' '|')"
OUT="$(diag_run 0)"
[ "${OUT}" = $'flag=0\nreset\nartifacts' ] && ok "without a failed check nothing is collected before the uninstall" || fail "no failure: $(printf '%s' "${OUT}" | tr '\n' '|')"
t_diag_order() { # every scenario collects before its own uninstall
  local f b d r
  for f in "${HE}/linux.sh:scenario_manual" "${HE}/linux.sh:scenario_one_command" "${HE}/linux.sh:scenario_upgrade" "${HE}/first-host.sh:scenario_first_host"; do
    b="$(body_of "${f%%:*}" "${f##*:}")"
    d="$(printf '%s\n' "${b}" | grep -n 'he_diag_before_uninstall' | head -n 1 | cut -d: -f1)"
    r="$(printf '%s\n' "${b}" | grep -n 'he_reset_host' | tail -n 1 | cut -d: -f1)"
    [ -n "${d}" ] && [ -n "${r}" ] && [ "${d}" -lt "${r}" ] || { echo "${f##*:}: the diagnostics do not come before he_reset_host"; return 1; }
  done
}
expect_ok "every scenario collects the diagnostics before its own uninstall" t_diag_order
t_package_notes() { # the update helper notes the package status after the first attempt
  body_of "${HE}/linux.sh" he_update_with_rollback | grep -q 'he_package_note "${upd}" "package status of the updater after the first attempt"'
}
expect_ok "he_update_with_rollback notes the error text of the first attempt" t_package_notes

# ---- the token of the job first-host ----------------------------------------------------------------------------------------------
# fh_release_token with stand-ins: he_sudo only reports, he_mask_file records, the configuration is the one of the production setup.
fh_token_run() { # cfg-variant token
  local variant="$1" token="$2" dir="${W}/fh"
  rm -rf "${dir}"; mkdir -p "${dir}/secrets"
  case "${variant}" in
    commented) printf 'server:\n  publicUrl: https://x\n# releases:\n#   tokenFile: /etc/myriarchd/secrets/github-token\ngitops:\n  enabled: false\n' > "${dir}/myriarchd.yaml" ;;
    older) printf 'server:\n  publicUrl: https://x\ngitops:\n  enabled: false\n' > "${dir}/myriarchd.yaml" ;;
  esac
  env HOST_E2E_GITHUB_TOKEN="${token}" GITHUB_ACTIONS=true bash -c '
    . "$1"; HE_DIR="$2"; HE_RESULTS="$2/results.txt"; : > "${HE_RESULTS}"
    sed -n "/^FH_TOKEN_PATH=/,/^}/p" "$3" > "$2/fh-token.sh"; . "$2/fh-token.sh"
    FH_DIR="$2"; FH_TAG=v9.9.9
    he_sudo() { echo "gate: $*" >&2; case "$1" in chown) chmod 0600 "${@: -1}" ;; esac; if [ "$1" = stat ]; then echo "400 65532:65532"; fi; }
    fh_release_token; echo "rc=$? unset=${HOST_E2E_GITHUB_TOKEN:-gone}"
    echo "files=${HE_SECRET_FILES:-}"' _ "${LIB}" "${dir}" "${FHSCRIPT}" 2>&1
}
SECRET_VALUE="ghs_NotARealTokenValue0123456789"
OUT="$(fh_token_run commented "${SECRET_VALUE}")"
case "${OUT}" in *"rc=0 unset=gone"*) ok "fh_release_token: the variable is unset after the use" ;; *) fail "fh_release_token rc: $(printf '%s' "${OUT}" | tr '\n' '|')" ;; esac
[ "$(cat "${W}/fh/secrets/github-token")" = "${SECRET_VALUE}" ] && ok "... the file holds the token only, without a newline" || fail "the token file: $(od -c "${W}/fh/secrets/github-token" | head -n 2)"
case "${OUT}" in *"gate: chown 65532:65532 ${W}/fh/secrets/github-token"*"gate: chmod 0400 ${W}/fh/secrets/github-token"*) ok "... owner 65532 and mode 0400, as the installation guide says" ;; *) fail "owner and mode: $(printf '%s' "${OUT}" | tr '\n' '|')" ;; esac
case "${OUT}" in *"::add-mask::${SECRET_VALUE}"*) ok "... masked in the log of the runner" ;; *) fail "the token is not masked" ;; esac
case "${OUT}" in *"files=${W}/fh/secrets/github-token"*) ok "... registered as a secret file, so that the upload is checked for its content" ;; *) fail "HE_SECRET_FILES: $(printf '%s' "${OUT}" | grep '^files=')" ;; esac
printf '%s\n' "${OUT}" | grep -v '^::add-mask::' | grep -qF "${SECRET_VALUE}" && fail "the token is printed in the output" || ok "... and printed nowhere else"
grep -qx 'releases:' "${W}/fh/myriarchd.yaml" && grep -qx '  tokenFile: /etc/myriarchd/secrets/github-token' "${W}/fh/myriarchd.yaml" && ! grep -q '^# releases:' "${W}/fh/myriarchd.yaml" \
  && ok "... and releases.tokenFile is enabled in myriarchd.yaml" || fail "myriarchd.yaml: $(cat "${W}/fh/myriarchd.yaml")"
[ ! -e "${W}/fh/myriarchd.yaml.bak" ] && ok "... without a backup file" || fail "a backup of myriarchd.yaml is left"
OUT="$(fh_token_run commented "")"
[ ! -e "${W}/fh/secrets/github-token" ] && grep -q '^# releases:' "${W}/fh/myriarchd.yaml" && ok "without the variable the script runs as before: no file, no change" || fail "no token: $(printf '%s' "${OUT}" | tr '\n' '|')"
OUT="$(fh_token_run older "${SECRET_VALUE}")"
[ ! -e "${W}/fh/secrets/github-token" ] && case "${OUT}" in *"rc=0 unset=gone"*"SKIP"*|*"SKIP"*"rc=0 unset=gone"*) true ;; *) false ;; esac \
  && ok "a myriarchd.yaml without the commented lines gets no token (SKIP), and the variable is unset" || fail "older release: $(printf '%s' "${OUT}" | tr '\n' '|')"
t_token_step() { # the workflow gives the token to the step of first-host only, as github.token, and never as a secrets expression
  local wf="${ROOT}/.github/workflows/host-e2e.yml"
  [ "$(grep -c 'HOST_E2E_GITHUB_TOKEN' "${wf}")" = 1 ] || { echo "the variable is not set exactly once"; return 1; }
  grep -q 'HOST_E2E_GITHUB_TOKEN: \${{ github.token }}' "${wf}" || { echo "not github.token"; return 1; }
  ! grep -q 'secrets\.' "${wf}" || { echo "a secrets expression"; return 1; }
  awk '/^  first-host:/ { on = 1 } on && /HOST_E2E_GITHUB_TOKEN/ { found = 1 } /^  windows:/ { on = 0 } END { exit !found }' "${wf}"
}
expect_ok "the token reaches the step of the job first-host only, as github.token" t_token_step
t_token_order() { # the token comes between the blocks secrets and start
  local b s t st
  b="$(body_of "${FHSCRIPT}" scenario_first_host)"
  s="$(printf '%s\n' "${b}" | grep -n 'for b in files hostname certificate secrets' | head -n 1 | cut -d: -f1)"
  t="$(printf '%s\n' "${b}" | grep -n 'fh_release_token' | head -n 1 | cut -d: -f1)"
  st="$(printf '%s\n' "${b}" | grep -n 'fh_block start' | head -n 1 | cut -d: -f1)"
  [ -n "${s}" ] && [ -n "${t}" ] && [ -n "${st}" ] && [ "${s}" -lt "${t}" ] && [ "${t}" -lt "${st}" ]
}
expect_ok "first-host.sh writes the token between the blocks secrets and start" t_token_order

finish_tests "host-e2e-test"
