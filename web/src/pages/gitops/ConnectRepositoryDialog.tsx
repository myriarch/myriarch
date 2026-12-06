// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

import {
  Alert,
  Anchor,
  Button,
  Code,
  Group,
  Modal,
  Select,
  Stack,
  Text,
  TextInput,
} from '@mantine/core';
import { IconExternalLink, IconInfoCircle } from '@tabler/icons-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { CopyIconButton } from '@/components/CopyButton';
import {
  BRANCH_PATTERN,
  COMPOSE_SECRET_COMMAND,
  DEFAULT_USERNAME,
  KUBERNETES_SECRET_COMMAND,
  USERNAME_PATTERN,
  checkRepoUrl,
  hasCredentials,
  helmValues,
  pathOk,
  providerOfHost,
  serverBlock,
  tokenPageUrl,
  type Provider,
  type ServerKind,
} from './connect';

const SERVER_KINDS: ServerKind[] = ['ghes', 'gitlabSelfManaged', 'other'];

function CodeBlock({ title, text }: { title: string; text: string }) {
  return (
    <Stack gap={4}>
      <Group justify="space-between" wrap="nowrap">
        <Text fz="sm" fw={600}>
          {title}
        </Text>
        <CopyIconButton text={text} />
      </Group>
      <Code block fz="xs" style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>
        {text}
      </Code>
    </Stack>
  );
}

/**
 * The dialog "Connect a repository": it generates the settings and the commands for a Git repository in the browser. It never
 * talks to the server. The fields live in the state of this component only, so closing the dialog drops them; nothing writes
 * them to a URL or to the storage of the browser. There is no token field: the token goes into a Secret by the commands.
 */
export function ConnectRepositoryDialog({
  opened,
  onClose,
}: {
  opened: boolean;
  onClose: () => void;
}) {
  return opened ? <ConnectModal onClose={onClose} /> : null;
}

function ConnectModal({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation();
  const [url, setUrl] = useState('');
  const [cleared, setCleared] = useState(false);
  const [branch, setBranch] = useState('main');
  const [path, setPath] = useState('');
  const [username, setUsername] = useState('');
  const [kind, setKind] = useState<ServerKind | null>(null);
  const [target, setTarget] = useState<string>('kubernetes');

  const onUrl = (raw: string) => {
    // A URL with a user name or password is refused and removed from the field at once.
    if (hasCredentials(raw)) {
      setUrl('');
      setCleared(true);
      return;
    }
    setCleared(false);
    setUrl(raw);
  };

  const problem = url.trim() === '' ? null : checkRepoUrl(url);
  const urlOk = url.trim() !== '' && problem === null;
  const known = urlOk ? providerOfHost(url) : undefined;
  const provider: Provider | undefined = known ?? (urlOk && kind ? kind : undefined);
  const needsUsername =
    provider === 'gitlab' || provider === 'gitlabSelfManaged' || provider === 'other';
  const user = needsUsername
    ? username.trim() || (provider === 'other' ? DEFAULT_USERNAME : '')
    : DEFAULT_USERNAME;
  const branchOk = BRANCH_PATTERN.test(branch.trim());
  const pathValid = pathOk(path.trim());
  const userOk = USERNAME_PATTERN.test(user);
  const ready = !!provider && branchOk && pathValid && userOk;
  const input = { repoUrl: url.trim(), branch: branch.trim(), path: path.trim(), username: user };
  const tokenPage = provider ? tokenPageUrl(provider, url) : undefined;
  const selfHosted =
    provider === 'ghes' || provider === 'gitlabSelfManaged' || provider === 'other';

  return (
    <Modal
      opened
      onClose={onClose}
      title={t('gitops.connect.title')}
      size="xl"
      closeOnClickOutside={false}
    >
      <Stack gap="md">
        <Text fz="sm" c="dimmed">
          {t('gitops.connect.intro')}
        </Text>
        <TextInput
          label={t('gitops.connect.url')}
          description={t('gitops.connect.urlHint')}
          placeholder="https://github.com/example/gitops.git"
          value={url}
          onChange={(e) => onUrl(e.currentTarget.value)}
          autoComplete="off"
          spellCheck={false}
          error={
            cleared
              ? t('gitops.connect.credentialsCleared')
              : problem
                ? t(`gitops.connect.urlError.${problem}`)
                : undefined
          }
        />
        <Group grow align="flex-start">
          <TextInput
            label={t('gitops.connect.branch')}
            value={branch}
            onChange={(e) => setBranch(e.currentTarget.value)}
            autoComplete="off"
            error={branchOk ? undefined : t('gitops.connect.branchInvalid')}
          />
          <TextInput
            label={t('gitops.connect.path')}
            description={t('gitops.connect.pathHint')}
            placeholder="config"
            value={path}
            onChange={(e) => setPath(e.currentTarget.value)}
            autoComplete="off"
            error={pathValid ? undefined : t('gitops.connect.pathInvalid')}
          />
        </Group>

        {urlOk && !known && (
          <Select
            label={t('gitops.connect.kind')}
            description={t('gitops.connect.kindHint')}
            placeholder={t('gitops.connect.kindPlaceholder')}
            data={SERVER_KINDS.map((k) => ({ value: k, label: t(`gitops.connect.kinds.${k}`) }))}
            value={kind}
            onChange={(v) => setKind(v as ServerKind | null)}
            allowDeselect={false}
          />
        )}

        {provider && (
          <>
            <Stack gap={4}>
              <Text fz="sm" fw={600}>
                {t('gitops.connect.tokenTitle')}
              </Text>
              <Text fz="sm">{t(`gitops.connect.token.${provider}`)}</Text>
              {tokenPage && (
                <Anchor href={tokenPage} target="_blank" rel="noopener noreferrer" fz="sm">
                  <Group gap={4} wrap="nowrap" component="span">
                    {t('gitops.connect.tokenPage')}
                    <IconExternalLink size={12} />
                  </Group>
                </Anchor>
              )}
            </Stack>
            {needsUsername && (
              <TextInput
                label={t('gitops.connect.username')}
                description={t(
                  `gitops.connect.usernameHint.${provider === 'other' ? 'other' : 'gitlab'}`,
                )}
                placeholder={provider === 'other' ? DEFAULT_USERNAME : 'gitlab+deploy-token-1'}
                value={username}
                onChange={(e) => setUsername(e.currentTarget.value)}
                autoComplete="off"
                error={!username.trim() || userOk ? undefined : t('gitops.connect.usernameInvalid')}
              />
            )}
            {selfHosted && (
              <Alert
                color="blue"
                variant="light"
                icon={<IconInfoCircle size={18} />}
                title={t('gitops.connect.hints.title')}
              >
                <Stack gap={4}>
                  <Text fz="sm">{t('gitops.connect.hints.cidrs')}</Text>
                  <Text fz="sm">{t('gitops.connect.hints.ca')}</Text>
                  <Text fz="sm">{t('gitops.connect.hints.port')}</Text>
                </Stack>
              </Alert>
            )}
          </>
        )}

        {ready && (
          <Stack gap="sm" data-testid="connect-output">
            <Group gap="xs">
              {(['kubernetes', 'compose'] as const).map((k) => (
                <Button
                  key={k}
                  size="xs"
                  variant={target === k ? 'filled' : 'default'}
                  onClick={() => setTarget(k)}
                  aria-pressed={target === k}
                >
                  {t(`gitops.connect.target.${k}`)}
                </Button>
              ))}
            </Group>
            {target === 'kubernetes' ? (
              <>
                <CodeBlock title={t('gitops.connect.step1')} text={KUBERNETES_SECRET_COMMAND} />
                <Text fz="xs" c="dimmed">
                  {t('gitops.connect.kubernetesSecretHint')}
                </Text>
                <CodeBlock title={t('gitops.connect.stepValues')} text={helmValues(input)} />
                <Text fz="xs" c="dimmed">
                  {t('gitops.connect.kubernetesNext')}
                </Text>
              </>
            ) : (
              <>
                <CodeBlock title={t('gitops.connect.step1')} text={COMPOSE_SECRET_COMMAND} />
                <CodeBlock title={t('gitops.connect.stepBlock')} text={serverBlock(input)} />
                <Text fz="xs" c="dimmed">
                  {t('gitops.connect.composeNext')}
                </Text>
              </>
            )}
          </Stack>
        )}

        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>
            {t('common.close')}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}
