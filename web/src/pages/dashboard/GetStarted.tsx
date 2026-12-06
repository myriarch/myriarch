// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

import { Anchor, Button, Code, Group, List, Stack, Text, ThemeIcon } from '@mantine/core';
import { IconCheck, IconCircle } from '@tabler/icons-react';
import { useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useFleets } from '@/api/hooks/fleets';
import type { OverviewStats } from '@/api/types';
import { useAuth } from '@/auth/useAuth';
import { AddHostDialog } from '@/components/AddHostDialog';
import { SectionCard } from '@/components/SectionCard';
import { ConnectRepositoryDialog } from '@/pages/gitops/ConnectRepositoryDialog';
import { SERVER_BINARY, STORAGE_KEY_PREFIX, WEBSITE } from '@/brand';
import { readStorage, writeStorage } from '@/lib/storage';

const DISMISSED_KEY = STORAGE_KEY_PREFIX + 'getStarted.dismissed';
const TEMPLATE_URL = `${WEBSITE}/docs/tasks/manage-many-collectors/`;
const AUTH_GUIDE_URL = `${WEBSITE}/docs/operations/authentication/`;

interface Step {
  id: string;
  done: boolean;
  title: string;
  text: ReactNode;
  action?: ReactNode;
}

/**
 * The first-time setup on the dashboard: sign-in that lasts, a Git repository, a fleet and a first host.
 * Every state is read from endpoints that exist; the only thing stored is that an administrator closed the card.
 */
export function GetStarted({ stats }: { stats: OverviewStats }) {
  const { t } = useTranslation();
  const { me, config } = useAuth();
  const fleets = useFleets();
  const [dismissed, setDismissed] = useState(() => readStorage(DISMISSED_KEY) === '1');
  const [addHostOpen, setAddHostOpen] = useState(false);
  const [connectOpen, setConnectOpen] = useState(false);

  if (dismissed || me?.role !== 'admin' || !fleets.data) return null;

  // A session from the one-time token ends with the token: nothing else gives access yet.
  const keepAccess =
    me.authMethod === 'bootstrap' &&
    !!config &&
    !config.bootstrapPasswordEnabled &&
    !config.oidcEnabled;

  const steps: Step[] = [];
  if (keepAccess) {
    steps.push({
      id: 'keepAccess',
      done: false,
      title: t('getStarted.keepAccess.title'),
      text: (
        <>
          <Text fz="sm" c="dimmed">
            {t('getStarted.keepAccess.text')}
          </Text>
          <List fz="sm" mt={4} spacing={2}>
            <List.Item>
              <Code>{`${SERVER_BINARY} auth hash-password`}</Code>
            </List.Item>
            <List.Item>
              <Code>auth.bootstrapAdmin.passwordHashFile</Code>
            </List.Item>
          </List>
          <Text fz="sm" c="dimmed" mt={4}>
            {t('getStarted.keepAccess.sso')}{' '}
            <Anchor href={AUTH_GUIDE_URL} target="_blank" rel="noreferrer" fz="sm">
              {t('getStarted.keepAccess.guide')}
            </Anchor>
          </Text>
        </>
      ),
    });
  }
  steps.push(
    {
      id: 'connectGit',
      done: stats.gitops.state === 'ok',
      title: t('getStarted.connectGit.title'),
      text: (
        <Text fz="sm" c="dimmed">
          {t('getStarted.connectGit.text')}
        </Text>
      ),
      action: (
        <Button size="xs" variant="light" onClick={() => setConnectOpen(true)}>
          {t('getStarted.connectGit.action')}
        </Button>
      ),
    },
    {
      id: 'fleet',
      done: fleets.data.items.length > 0,
      title: t('getStarted.fleet.title'),
      text: (
        <Text fz="sm" c="dimmed">
          {t('getStarted.fleet.text')}
        </Text>
      ),
      action: (
        <Button
          component="a"
          href={TEMPLATE_URL}
          target="_blank"
          rel="noreferrer"
          size="xs"
          variant="light"
        >
          {t('getStarted.fleet.action')}
        </Button>
      ),
    },
    {
      id: 'addHost',
      done: stats.agents.total > 0,
      title: t('getStarted.addHost.title'),
      text: (
        <Text fz="sm" c="dimmed">
          {t('getStarted.addHost.text')}
        </Text>
      ),
      action: (
        <Button size="xs" variant="light" onClick={() => setAddHostOpen(true)}>
          {t('getStarted.addHost.action')}
        </Button>
      ),
    },
  );

  if (steps.every((s) => s.done)) return null;

  const dismiss = () => {
    writeStorage(DISMISSED_KEY, '1');
    setDismissed(true);
  };

  return (
    <SectionCard
      title={t('getStarted.title')}
      description={t('getStarted.subtitle')}
      actions={
        <Button size="xs" variant="subtle" color="gray" onClick={dismiss}>
          {t('getStarted.dismiss')}
        </Button>
      }
    >
      <Stack gap="sm" data-testid="get-started">
        {steps.map((s) => (
          <Group key={s.id} align="flex-start" wrap="nowrap" data-testid={`get-started-${s.id}`}>
            <ThemeIcon
              size={24}
              radius="xl"
              variant="light"
              color={s.done ? 'teal' : 'gray'}
              role="img"
              aria-label={s.done ? t('getStarted.done') : t('getStarted.open')}
            >
              {s.done ? <IconCheck size={14} /> : <IconCircle size={14} />}
            </ThemeIcon>
            <Stack gap={4} style={{ flex: 1 }}>
              <Text fw={600} fz="sm">
                {s.title}
              </Text>
              {s.text}
              {!s.done && s.action}
            </Stack>
          </Group>
        ))}
      </Stack>
      <ConnectRepositoryDialog opened={connectOpen} onClose={() => setConnectOpen(false)} />
      <AddHostDialog opened={addHostOpen} onClose={() => setAddHostOpen(false)} />
    </SectionCard>
  );
}
