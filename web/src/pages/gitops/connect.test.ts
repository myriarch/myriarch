// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from 'vitest';
import {
  COMPOSE_SECRET_COMMAND,
  KUBERNETES_SECRET_COMMAND,
  checkRepoUrl,
  hasCredentials,
  helmValues,
  pathOk,
  providerOfHost,
  serverBlock,
  tokenPageUrl,
} from './connect';
import urls from './testdata/git-urls.json';
import githubMyriarchd from './testdata/github.myriarchd.yaml?raw';
import githubValues from './testdata/github.values.yaml?raw';
import gitlabMyriarchd from './testdata/gitlab.myriarchd.yaml?raw';
import gitlabValues from './testdata/gitlab.values.yaml?raw';
import secretCompose from './testdata/secret-compose.txt?raw';
import secretKubernetes from './testdata/secret-kubernetes.txt?raw';

// The same table runs against checkProductionGitURL in internal/configload (TestGitURLTable).
describe('the URL rule', () => {
  it.each(urls)('$url', (c) => {
    const problem = checkRepoUrl(c.url);
    expect(problem === null).toBe(c.ok);
    if (!c.ok) expect(problem).toBe((c as { problem: string }).problem);
  });

  it('finds credentials in any scheme', () => {
    expect(hasCredentials('https://user@example.com/x')).toBe(true);
    expect(hasCredentials('https://example.com/x@y')).toBe(false);
    expect(hasCredentials('  https://u:p@example.com')).toBe(true);
  });
});

describe('the provider', () => {
  it('follows from the host of github.com and gitlab.com only', () => {
    expect(providerOfHost('https://github.com/example/gitops.git')).toBe('github');
    expect(providerOfHost('https://GitLab.com/example/gitops.git')).toBe('gitlab');
    expect(providerOfHost('https://git.example.com/example/gitops.git')).toBeUndefined();
    expect(providerOfHost('https://github.com.example.com/x')).toBeUndefined();
    expect(providerOfHost('http://github.com/x')).toBeUndefined();
  });

  it('links the token page of each provider', () => {
    const gh = 'https://github.com/example/gitops.git';
    expect(tokenPageUrl('github', gh)).toBe(
      'https://github.com/settings/personal-access-tokens/new',
    );
    expect(tokenPageUrl('ghes', 'https://git.example.com/a/b.git')).toBe(
      'https://git.example.com/settings/personal-access-tokens/new',
    );
    expect(tokenPageUrl('gitlab', 'https://gitlab.com/example/platform/gitops.git')).toBe(
      'https://gitlab.com/example/platform/gitops/-/settings/repository#js-deploy-tokens',
    );
    expect(tokenPageUrl('other', gh)).toBeUndefined();
    expect(tokenPageUrl('github', 'ssh://git@github.com/a/b.git')).toBeUndefined();
  });
});

describe('the fields', () => {
  it('accepts relative directories only', () => {
    for (const p of ['', 'config', 'a/b', 'a-b_c.d']) expect(pathOk(p)).toBe(true);
    for (const p of ['/etc', '..', 'a/../b', './a', 'a//b', 'a b', 'a/'])
      expect(pathOk(p)).toBe(false);
  });
});

describe('the generated output equals the goldens', () => {
  const github = {
    repoUrl: 'https://github.com/example/gitops.git',
    branch: 'main',
    path: '',
    username: 'oauth2',
  };
  const gitlab = {
    repoUrl: 'https://gitlab.com/example/platform/gitops.git',
    branch: 'release/1',
    path: 'config',
    username: 'gitlab+deploy-token-1',
  };

  it('for GitHub', () => {
    expect(helmValues(github)).toBe(githubValues);
    expect(serverBlock(github)).toBe(githubMyriarchd);
  });

  it('for GitLab with a path', () => {
    expect(helmValues(gitlab)).toBe(gitlabValues);
    expect(serverBlock(gitlab)).toBe(gitlabMyriarchd);
  });

  it('for the secret commands', () => {
    expect(KUBERNETES_SECRET_COMMAND).toBe(secretKubernetes);
    expect(COMPOSE_SECRET_COMMAND).toBe(secretCompose);
  });

  it('quotes a value that YAML would read as another type', () => {
    expect(helmValues({ ...github, branch: 'true' })).toContain('branch: "true"');
  });

  it('reads the token from the keyboard and keeps it out of the arguments', () => {
    for (const cmd of [secretKubernetes, secretCompose]) {
      expect(cmd).toContain('read -rs GIT_TOKEN');
      // The token is only ever used as a variable that a builtin prints to a pipe or a redirect.
      expect(cmd.match(/\$GIT_TOKEN/g)).toHaveLength(1);
      expect(cmd).not.toMatch(/mktemp|\/tmp\//);
    }
    // The braces make the shell read the whole block before read runs, also with a pasted block that runs line by line.
    for (const cmd of [secretKubernetes, secretCompose]) {
      expect(cmd).toMatch(/\n\{\n[\s\S]*read -rs GIT_TOKEN[\s\S]*\n\}\n$/);
    }
    expect(secretKubernetes).toContain('--patch-file /dev/stdin');
    expect(secretKubernetes).not.toMatch(/kubectl[^\n]*create/);
    // An earlier file (owner 65532, mode 0400) goes first, and umask 077 applies to the write only.
    expect(secretCompose).toContain('rm -f secrets/git-token\n');
    expect(secretCompose).toContain('( umask 077; printf');
    expect(secretCompose).not.toMatch(/^umask/m);
    expect(secretCompose).toContain('chmod 0400');
    expect(secretCompose).toContain('chown 65532:65532');
  });
});
