// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

/**
 * The logic of the dialog "Connect a repository": the check of the URL, the provider that follows from the host, and the
 * texts that the dialog generates. Everything runs in the browser; nothing here talks to the server.
 *
 * The URL rule mirrors checkProductionGitURL (internal/configload/validate.go) for https URLs. The table
 * testdata/git-urls.json drives this check and a Go test against the Go function, so the two cannot drift.
 */

export type ServerKind = 'ghes' | 'gitlabSelfManaged' | 'other';
export type Provider = 'github' | 'gitlab' | ServerKind;
export type UrlProblem = 'empty' | 'notHttps' | 'credentials' | 'invalid';

/** The file of the token in the container: key git-token of the Secret (Kubernetes) or secrets/git-token (Compose). */
export const TOKEN_FILE = '/etc/myriarchd/secrets/git-token';
export const CLONE_DIR = '/var/lib/myriarchd/gitops';
/** The token user of a Git server that does not ask for a particular one (the default of the chart). */
export const DEFAULT_USERNAME = 'oauth2';

/** True when the text has a user name or password before the host (https://user@host). */
export function hasCredentials(raw: string): boolean {
  return /^[A-Za-z][A-Za-z0-9+.-]*:\/\/[^/?#]*@/.test(raw.trim());
}

/** Why the URL is not acceptable, or null. */
export function checkRepoUrl(raw: string): UrlProblem | null {
  const s = raw.trim();
  if (s === '') return 'empty';
  if (!s.startsWith('https://')) return 'notHttps';
  // The URL class takes https:///host/path for host/path; Go reads an empty host.
  if (/^https:\/\/[/?#]|^https:\/\/$/.test(s)) return 'invalid';
  let u: URL;
  try {
    u = new URL(s);
  } catch {
    return 'invalid';
  }
  if (u.hostname === '') return 'invalid';
  if (u.username !== '' || u.password !== '' || hasCredentials(s)) return 'credentials';
  return null;
}

/** github.com is GitHub and gitlab.com is GitLab; any other host needs an answer of the person. */
export function providerOfHost(raw: string): 'github' | 'gitlab' | undefined {
  if (checkRepoUrl(raw) !== null) return undefined;
  const host = new URL(raw.trim()).hostname.toLowerCase();
  if (host === 'github.com') return 'github';
  if (host === 'gitlab.com') return 'gitlab';
  return undefined;
}

/** The page where the token is created, or undefined when the server is not known. */
export function tokenPageUrl(provider: Provider, raw: string): string | undefined {
  if (checkRepoUrl(raw) !== null) return undefined;
  const u = new URL(raw.trim());
  switch (provider) {
    case 'github':
    case 'ghes':
      return `${u.origin}/settings/personal-access-tokens/new`;
    case 'gitlab':
    case 'gitlabSelfManaged': {
      const project = u.pathname.replace(/^\/+|\/+$/g, '').replace(/\.git$/, '');
      return `${u.origin}/${project}/-/settings/repository#js-deploy-tokens`;
    }
    default:
      return undefined;
  }
}

/** A branch name that cannot be taken for an option or leave the repository. */
export const BRANCH_PATTERN = /^[A-Za-z0-9_][A-Za-z0-9._/-]*$/;
/** A relative directory without a dot-dot segment. */
export const PATH_PATTERN = /^[A-Za-z0-9_.-]+(\/[A-Za-z0-9_.-]+)*$/;
/** The user name of a token. */
export const USERNAME_PATTERN = /^[A-Za-z0-9_][A-Za-z0-9._+-]*$/;

export function pathOk(p: string): boolean {
  return p === '' || (PATH_PATTERN.test(p) && !p.split('/').some((s) => s === '.' || s === '..'));
}

export interface ConnectInput {
  repoUrl: string;
  branch: string;
  /** Empty: the root of the repository. */
  path: string;
  username: string;
}

/** A plain YAML scalar when that is safe, a double-quoted one (JSON) otherwise. */
function yamlScalar(s: string): string {
  const plain =
    /^[A-Za-z0-9_][A-Za-z0-9_./:@+-]*$/.test(s) &&
    !/^(true|false|null|yes|no|on|off|y|n|[0-9.+-]+)$/i.test(s);
  return plain ? s : JSON.stringify(s);
}

function gitopsLines(i: ConnectInput, cloneDir: boolean): string[] {
  return [
    'enabled: true',
    `repoUrl: ${yamlScalar(i.repoUrl.trim())}`,
    `branch: ${yamlScalar(i.branch)}`,
    ...(i.path ? [`path: ${yamlScalar(i.path)}`] : []),
    ...(cloneDir ? [`cloneDir: ${CLONE_DIR}`] : []),
    'auth:',
    `  username: ${yamlScalar(i.username)}`,
    `  tokenFile: ${TOKEN_FILE}`,
  ];
}

/** Values of the Helm chart (deploy/helm/myriarch). */
export function helmValues(i: ConnectInput): string {
  const lines = ['config:', '  gitops:', ...gitopsLines(i, false).map((l) => `    ${l}`)];
  return lines.join('\n') + '\n';
}

/** The block of myriarchd.yaml that fits deploy/compose/production. */
export function serverBlock(i: ConnectInput): string {
  return ['gitops:', ...gitopsLines(i, true).map((l) => `  ${l}`)].join('\n') + '\n';
}

/**
 * Adds the key git-token to the Secret that already holds database-dsn. The merge patch is read from stdin: the token is not in
 * an argument list and in no file. It never creates the Secret. The braces make the shell read the whole block before `read` runs,
 * also when the shell runs a pasted block line by line.
 */
export const KUBERNETES_SECRET_COMMAND = `# bash. Adds the key git-token to the existing Secret; it never creates one.
NAMESPACE=myriarch           # the namespace of the release
SECRET=myriarch-secrets      # existingSecret of the chart
{
printf 'Git token: '; read -rs GIT_TOKEN; echo
printf '{"data":{"git-token":"%s"}}' "$(printf '%s' "$GIT_TOKEN" | base64 | tr -d '\\n')" \\
  | kubectl --namespace "$NAMESPACE" patch secret "$SECRET" --type merge --patch-file /dev/stdin
unset GIT_TOKEN
}
`;

/**
 * Writes secrets/git-token with the mode 0400 for the user 65532 of the image; the token is not in an argument list. An earlier
 * file (owner 65532, mode 0400) is removed first, and umask 077 applies to the write only. The braces make the shell read the
 * whole block before \`read\` runs, also when the shell runs a pasted block line by line.
 */
export const COMPOSE_SECRET_COMMAND = `# bash, in the directory with compose.yaml.
{
printf 'Git token: '; read -rs GIT_TOKEN; echo
rm -f secrets/git-token
( umask 077; printf '%s' "$GIT_TOKEN" > secrets/git-token )
unset GIT_TOKEN
sudo chown 65532:65532 secrets/git-token
sudo chmod 0400 secrets/git-token
}
`;
