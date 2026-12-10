#!/usr/bin/env bash
# Copyright The Myriarch Authors
# SPDX-License-Identifier: Apache-2.0

# Test of the start page docs/getting-started/first-host.md: the production Compose setup, a GitOps repository and one Linux host in
# its fleet, with the commands of the page run unchanged. It runs on a throwaway runner of GitHub Actions
# (.github/workflows/host-e2e.yml, job first-host) and nowhere else, with the guard of lib.sh (CI=true, HOST_E2E=1, Linux, not root,
# a host without a trace of an installation): it starts containers, edits /etc/hosts and installs the host services.
#
#   scripts/host-e2e/first-host.sh
#
# The code blocks of the page that follow a marker line `<!-- first-host: NAME -->` are extracted (he_page_block) and run in this order
# with these documented variables (the table of the page): MYRIARCH_VERSION, MYRIARCH_HOST, MYRIARCH_ADMIN_PASSWORD, GITOPS_URL,
# GITOPS_BRANCH and GITOPS_PATH. The blocks without a marker are what a person does (create a repository, a token, click in the web
# UI); this script replaces them with the calls that the web UI makes: the sign-in of the bootstrap admin, an enrollment token and the
# rendering of the install command (POST /api/v1/install/commands), which it runs unchanged.
#
# The version is HOST_E2E_RELEASE_TAG (a release or a candidate, vX.Y.Z or vX.Y.Z-rc.N) or, when it is empty, the newest published
# release. A release that has no deploy/compose/production (before v0.4.0) is skipped without a tag and fails with one. The Git source
# is the public repository of the project, read anonymously, with the directory gitops-template/config. The run ends with the
# uninstallation of the host and `docker compose down -v`. The time from the start to the host in its fleet goes to the job summary.
#
# HOST_E2E_GITHUB_TOKEN (the workflow passes the read-only token of the job, github.token): a shared runner address exhausts the
# anonymous limit of the GitHub API, and the release tracker of the server then answers unknown_version at "Add host". With the variable
# the script does what the page recommends for such an address (docs/operations/install-compose.md, "Optional: a GitHub token for the
# release tracker"): the token goes to secrets/github-token (owner 65532, mode 0400) and releases.tokenFile is enabled in myriarchd.yaml,
# between the blocks secrets and start. The token is masked, the file is checked in the upload for its content and is never uploaded, and
# the variable is unset after the use. Without the variable the script runs as before.
set -uo pipefail
# shellcheck source=scripts/host-e2e/lib.sh
. "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

PAGE="${HE_ROOT}/docs/getting-started/first-host.md"
FH_HOST=myriarch.test
FH_FLEET=linux-hosts
FH_SITE=first-host-01
FH_GOAL_MINUTES=15
FH_DIR=""
FH_STARTED=0

# the blocks of the page that this script runs, in this order (ci/tests/host-e2e-test.sh keeps the list and the page in step)
FH_BLOCKS="files hostname certificate secrets start template connect restart"

fh_gitops_ok() { [ "$(he_api GET /gitops/status | jq -r .state)" = ok ]; }
fh_registered() { [ -n "$(he_agent_id site.id "${FH_SITE}")" ]; }

# The token for the release tracker, as the installation guide describes it: a file with the mode of the other secrets and the two
# commented lines of myriarchd.yaml enabled. The secret is written by a builtin (it is in no argument list), masked, and the variable
# is gone afterwards. A myriarchd.yaml without the commented lines (an older release) gets no token and the step is a SKIP.
FH_TOKEN_PATH=/etc/myriarchd/secrets/github-token
fh_release_token() {
  local file="${FH_DIR}/secrets/github-token" cfg="${FH_DIR}/myriarchd.yaml"
  if [ -z "${HOST_E2E_GITHUB_TOKEN:-}" ]; then he_log "HOST_E2E_GITHUB_TOKEN is not set: the release tracker runs without a token"; return 0; fi
  if ! grep -qx '# releases:' "${cfg}" || ! grep -qx "#   tokenFile: ${FH_TOKEN_PATH}" "${cfg}"; then
    unset HOST_E2E_GITHUB_TOKEN
    he_skip "token for the release tracker" "the myriarchd.yaml of ${FH_TAG:-the release} has no commented lines for releases.tokenFile"
    return 0
  fi
  rm -f "${file}"
  ( umask 077; printf '%s' "${HOST_E2E_GITHUB_TOKEN}" > "${file}" )
  unset HOST_E2E_GITHUB_TOKEN
  he_mask_file "${file}"
  HE_SECRET_FILES="${HE_SECRET_FILES:+${HE_SECRET_FILES} }${file}"
  export HE_SECRET_FILES
  if ! he_sudo chown 65532:65532 "${file}" || ! he_sudo chmod 0400 "${file}"; then he_fail "secrets/github-token has owner 65532 and mode 0400"; return 1; fi
  sed -i.bak -e 's|^# releases:$|releases:|' -e "s|^#   tokenFile: ${FH_TOKEN_PATH}\$|  tokenFile: ${FH_TOKEN_PATH}|" "${cfg}" && rm -f "${cfg}.bak"
  he_check_eq "myriarchd.yaml enables releases.tokenFile" "releases:/  tokenFile: ${FH_TOKEN_PATH}" \
    "$(grep -x 'releases:' "${cfg}")/$(grep -x "  tokenFile: ${FH_TOKEN_PATH}" "${cfg}")"
  he_check_eq "secrets/github-token: mode, owner and group" "400 65532:65532" "$(he_sudo stat -c '%a %u:%g' "${file}")"
  he_pass "the job's read-only token is the token of the release tracker" "file secrets/github-token, content not printed"
}

# Runs one block of the page in a directory, as the page tells a person to: a shell with -e, the variables of the page in the environment.
fh_block() { # name [directory]
  local name="$1" dir="${2:-${FH_DIR}}" file="${HE_DIR}/block-$1.sh" log="${HE_DIR}/install-page-$1.log"
  if ! he_page_block "${PAGE}" "${name}" > "${file}" || [ ! -s "${file}" ]; then
    he_fail "block ${name} of the page" "no code block after the marker first-host: ${name}"
    return 1
  fi
  if ( cd "${dir}" && bash -eo pipefail "${file}" ) > "${log}" 2>&1; then
    he_pass "block ${name} of the page, run unchanged"
  else
    he_fail "block ${name} of the page, run unchanged" "$(tail -n 3 "${log}" | tr '\n' ' ' | cut -c1-250)"
    return 1
  fi
}

# The release to test: HOST_E2E_RELEASE_TAG, or the newest published release (the redirect of /releases/latest, no API quota).
fh_resolve_version() {
  local tag="${HE_RELEASE_TAG}"
  if [ -z "${tag}" ]; then
    tag="$(basename "$(curl -fsSLo /dev/null -w '%{url_effective}' --proto '=https' --retry 3 "$(he_brand Repository)/releases/latest")")"
  fi
  [[ "${tag}" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$ ]] || { he_fail "release to test" "'${tag}' is not of the form vX.Y.Z or vX.Y.Z-rc.N"; return 1; }
  FH_TAG="${tag}"
  MYRIARCH_VERSION="${tag#v}"
  export MYRIARCH_VERSION
}

fh_login() {
  local code
  rm -f "${HE_JAR}"
  ( umask 077; : > "${HE_JAR}" )
  code="$(jq -n '{username: "admin", password: env.MYRIARCH_ADMIN_PASSWORD}' \
    | he_curl -c "${HE_JAR}" -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' -d @- "${HE_BASE}/api/v1/auth/bootstrap-login")"
  HE_CSRF="$(awk -v n="$(he_brand CSRFCookie)" '$6 == n {print $7}' "${HE_JAR}")"
  [ "${code}" = 200 ] && [ -n "${HE_CSRF}" ]
}

# The log of the containers, for the artifacts of a failed run (the diagnostics of he_finish_scenario need the server, so this comes first).
fh_logs() {
  [ -n "${FH_DIR}" ] && [ -d "${FH_DIR}" ] || return 0
  if [ "${HE_FAILED}" -gt 0 ] || [ "${HE_ABORTED:-0}" = 1 ]; then
    ( cd "${FH_DIR}" && { docker compose ps; docker compose logs --no-color --tail 400; } > "${HE_DIR}/myriarchd.log" 2>&1 ) || true
  fi
}

# Takes the server down with its volumes and the name out of /etc/hosts.
fh_cleanup() {
  [ -n "${FH_DIR}" ] && [ -d "${FH_DIR}" ] || return 0
  ( cd "${FH_DIR}" && docker compose down -v --timeout 20 ) > "${HE_DIR}/install-compose-down.log" 2>&1 || true
  he_sudo sed -i "/ ${FH_HOST}\$/d" /etc/hosts 2>/dev/null || true
  FH_DIR=""
}

fh_on_exit() { # exit-status
  local rc="$1"
  if [ "${rc}" != 0 ]; then HE_ABORTED=1; fi
  fh_logs
  he_on_exit "${rc}"
  fh_cleanup
}

scenario_first_host() {
  local base token_file cmd_file col target elapsed minutes password_file b

  FH_DIR="${HE_DIR}/myriarch"
  token_file="${HE_DIR}/enrollment-token"
  cmd_file="${HE_DIR}/command.sh"
  password_file="${HE_DIR}/admin-password"
  HE_BASE="https://${FH_HOST}"
  FH_STARTED="${SECONDS}"

  he_section "0. what the page needs"
  for b in ${FH_BLOCKS}; do he_page_block "${PAGE}" "${b}" > /dev/null || { he_fail "the page has the block ${b}" "no marker first-host: ${b}"; return 1; }; done
  for b in docker curl jq openssl tar git python3; do he_have "${b}" || { he_fail "${b} is installed"; return 1; }; done
  docker compose version > "${HE_DIR}/install-docker.log" 2>&1 || { he_fail "docker compose (Compose v2) is available"; return 1; }
  he_port_free 443 || { he_fail "port 443 is free"; return 1; }
  fh_resolve_version || return 1
  base="https://raw.githubusercontent.com/myriarch/myriarch/${FH_TAG}/deploy/compose/production"
  if ! curl -fsSI --proto '=https' --retry 3 "${base}/compose.yaml" > /dev/null 2>&1; then
    if [ -n "${HE_RELEASE_TAG}" ]; then he_fail "${FH_TAG} has deploy/compose/production" "${base}/compose.yaml does not exist"; return 1; fi
    he_skip "${FH_TAG} has deploy/compose/production" "the newest release is older than v0.4.0: nothing to test yet"
    return 0
  fi
  he_pass "release to test" "${FH_TAG}"

  # The variables of the page. The password is random and masked; the repository is the public one of the project, read anonymously.
  ( umask 077; openssl rand -hex 16 > "${password_file}" )
  he_mask_file "${password_file}"
  MYRIARCH_HOST="${FH_HOST}"
  MYRIARCH_ADMIN_PASSWORD="$(cat "${password_file}")"
  GITOPS_URL="$(he_brand Repository).git"
  GITOPS_BRANCH=main
  GITOPS_PATH='gitops-template/config'
  export MYRIARCH_HOST MYRIARCH_ADMIN_PASSWORD GITOPS_URL GITOPS_BRANCH GITOPS_PATH

  # What a person does before the first block: a directory, and a name that resolves. The page makes secrets with
  # the usual umask 022 (mode 0755): the image user 65532 enters it through the bind mount, and the files in it get
  # owner 65532 and mode 0400 in the secrets block.
  ( umask 022; mkdir -p "${FH_DIR}/secrets" )
  ( umask 077; mkdir -p "${HE_TLS}" )
  printf '127.0.0.1 %s\n' "${FH_HOST}" | he_sudo tee -a /etc/hosts > /dev/null || { he_fail "name ${FH_HOST} added to /etc/hosts"; return 1; }

  he_section "1. the files, the certificate, the secrets, start and sign-in"
  for b in files hostname certificate secrets; do fh_block "${b}" || return 1; done
  # the content check of the artifacts also looks for these (read through sudo: they belong to user 65532, mode 0400)
  HE_SECRET_FILES="${password_file} ${FH_DIR}/secrets/postgres-password ${FH_DIR}/secrets/database-dsn ${FH_DIR}/secrets/admin-password-hash ${FH_DIR}/secrets/tls.key"
  export HE_SECRET_FILES
  # between the blocks secrets and start, as the page tells a person who runs behind a shared address
  fh_release_token || return 1
  fh_block start || return 1
  he_check_contains "server.publicUrl names the host" "https://${FH_HOST}" "$(grep '^  publicUrl:' "${FH_DIR}/myriarchd.yaml")"
  he_sudo cat "${FH_DIR}/secrets/tls-ca.crt" > "${HE_TLS}/ca.pem" || { he_fail "the CA of the server can be read"; return 1; }
  he_wait_for 60 he_curl -f -o /dev/null "${HE_BASE}/readyz"
  fh_login || { he_fail "sign in as admin with the bootstrap login"; return 1; }
  he_pass "sign in as admin with the bootstrap login"

  he_section "2. the template and the connection"
  mkdir -p "${HE_DIR}/your-repo"
  fh_block template "${HE_DIR}/your-repo" || return 1
  he_check_true "the template has config/fleets/${FH_FLEET}.yaml" test -f "${HE_DIR}/your-repo/config/fleets/${FH_FLEET}.yaml"
  fh_block connect || return 1
  fh_block restart || return 1
  fh_login || { he_fail "sign in again after the restart"; return 1; }
  he_wait_for 120 fh_gitops_ok
  he_check_eq "GitOps status" ok "$(he_api GET /gitops/status | jq -r .state)"
  he_check_contains "the fleets of the template are loaded" "${FH_FLEET}" "$(he_api GET /fleets | jq -r '[.items[].fleet.name] | join(",")')"

  he_section "3. add the host: the token and the command that the dialog renders"
  he_token_create first-host "${token_file}" || { he_fail "enrollment token created through the API"; return 1; }
  he_pass "enrollment token created through the API" "secret only in a file, masked in the log, not printed"
  # the server prepares the installer bundle of its release on the first request and answers 503 until it is ready
  if he_wait_for 240 he_command_render "${FH_FLEET}" "${FH_SITE}" "${token_file}" "${cmd_file}" datacenter; then
    he_pass "command rendered for linux/$(he_arch)" "variant token_inline, fleet ${FH_FLEET}, site datacenter/${FH_SITE}"
  else
    he_fail "command rendered for linux/$(he_arch)" "$(head -c 300 "${HE_DIR}/commands-response.json" 2>/dev/null | tr '\n' ' ')"
    return 1
  fi
  if he_command_run "${cmd_file}" "${HE_DIR}/install-command.log"; then
    he_pass "the command ran to the end, unchanged" "$(tail -n 1 "${HE_DIR}/install-command.log")"
  else
    he_fail "the command ran to the end, unchanged" "$(grep -E 'ERROR|WARNING' "${HE_DIR}/install-command.log" | tail -n 2 | tr '\n' ' ')"
    rm -f "${cmd_file}"
    return 1
  fi
  rm -f "${cmd_file}"
  if grep -qF -f "${token_file}" "${HE_DIR}/install-command.log"; then he_fail "the token is not in the output of the command" "it is"; else he_pass "the token is not in the output of the command"; fi

  he_section "4. the host is in its fleet"
  he_wait_for 240 fh_registered
  col="$(he_agent_id site.id "${FH_SITE}")"
  if [ -z "${col}" ]; then he_fail "collector registered" "no agent with site.id=${FH_SITE}"; return 1; fi
  he_wait_for 240 he_agent_is "${col}" .configSync in_sync
  he_wait_for 120 he_agent_is "${col}" .agent.health.healthy true
  target="$(he_api GET "/fleets/${FH_FLEET}" | jq -r '.status.versionTarget.version')"
  he_check_eq "the host is in its fleet: fleet / version / configuration / health" "${FH_FLEET}/${target}/in_sync/true" \
    "$(he_api GET "/agents/${col}" | jq -r '"\(.agent.assignment.fleetName // "?")/\(.agent.version)/\(.configSync)/\(.agent.health.healthy)"')"
  if he_wait_for 120 he_updater_linked "${col}"; then
    he_pass "myriarch-updater linked to the collector"
  else
    he_fail "myriarch-updater linked to the collector" "not linked after 120 s"
    return 1
  fi

  elapsed=$((SECONDS - FH_STARTED))
  minutes="$((elapsed / 60)) min $((elapsed % 60)) s"
  he_pass "first host in its fleet after ${minutes}" "goal about ${FH_GOAL_MINUTES} min, from the start of the job, including the downloads"
  if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
    printf '### First host: %s (goal: about %s minutes)\n\nFrom the start of the script to the healthy host in its fleet, release %s.\n\n' \
      "${minutes}" "${FH_GOAL_MINUTES}" "${FH_TAG}" >> "${GITHUB_STEP_SUMMARY}" 2>/dev/null || true
  fi

  he_section "5. uninstall, and nothing is left"
  # the logs of the containers and the diagnostics of the host come first, then the uninstall removes the host
  fh_logs
  he_diag_before_uninstall
  he_reset_host
}

main() {
  case "${1:-}" in
    -h | --help | help) echo "usage: scripts/host-e2e/first-host.sh (runs on a throwaway CI runner only: CI=true, HOST_E2E=1; see docs/development.md)" >&2; exit 0 ;;
  esac
  he_require_ci
  he_require_sudo
  he_init first-host
  HE_ABORTED=0
  trap 'fh_on_exit $?' EXIT
  trap 'he_log "interrupted"; exit 130' INT TERM
  he_require_fresh_host
  he_host_opt_default
  HE_ACTIVE=1
  scenario_first_host
  local rc=$?
  if [ "${rc}" != 0 ] && [ "${HE_FAILED}" = 0 ]; then he_fail "scenario first-host" "stopped early with status ${rc}"; fi
  fh_logs
  he_finish_scenario
  fh_cleanup
  [ "${HE_FAILED}" = 0 ]
}

main "$@"
