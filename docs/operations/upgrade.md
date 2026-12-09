---
title: "Upgrade myriarch"
weight: 50
description: "Upgrade the server, the database schema and the updaters, and go back if you must."
---

This page gives the order of work for an upgrade from one release to the next: the server, the collector chart and the hosts.
The complete list of changes is the [changelog](../../CHANGELOG.md). Upgrades are tested from the previous minor release (see
[What CI tests](#what-ci-tests)); what a release may change, and which updater versions a server supports, is in
[Compatibility and deprecation](tested-platforms.md#compatibility-and-deprecation). From v0.1.0 or v0.2.x, upgrade to v0.3.0 first, then to the release you want.

## Before you start

1. [Back up the database](backup-restore.md). A new version applies its migrations at start, and going back past a migration
   that raised the compatibility level means restoring this backup.
2. Read the sections "Upgrade notes" and "Deprecated" of every version you move to or skip in the [changelog](../../CHANGELOG.md).
   Each release says in the upgrade notes whether it has a migration, a new or changed setting or a new chart value, and the
   deprecated entries name what the next minor release removes or renames.
3. Check your values file against the chart of the new release (see [The values schema](install-helm.md#the-values-schema)).
   `helm lint` needs a local chart: run `helm pull oci://ghcr.io/myriarch/charts/myriarch --version <version> --untar` first, or
   run `helm template myriarch oci://ghcr.io/myriarch/charts/myriarch --version <version> -n myriarch -f myriarch-values.yaml`,
   which checks the schema as well.
4. Run the `myrctl validate --strict` of the new version on your GitOps repository before the upgrade
   ([Validate a GitOps repository](../tasks/validate-a-gitops-repository.md)). A new check warns for one minor release before it
   fails, and `--strict` shows the warning now.

## Server

Upgrade with the same values file as at the installation:

```bash
helm upgrade myriarch oci://ghcr.io/myriarch/charts/myriarch --version <version> -n myriarch -f myriarch-values.yaml
```

Do not use `--reuse-values`: it renders the new chart with the values of the installed release instead of the defaults of the new
chart, and values that the new chart added are then missing (see [The values schema](install-helm.md#the-values-schema)).

The chart does a rolling update, so for a short time replicas of the old and the new version run side by side. This is safe as long
as the migrations of the new version are compatible with the old one. The database records this as its compatibility level
([ADR-0036](../adr/0036-database-schema-compatibility-and-rollback.md)), and the changelog says for each release whether the level
changed. A migration that older replicas cannot work with needs one replica or a maintenance window; the notes of that release say so.

The schema is checked at every start:

- With `database.migrateOnStart` on (the default) the server applies the migrations that the database lacks, under a database lock,
  so that replicas that start together do not collide.
- With `database.migrateOnStart` off, a server that finds migrations missing refuses to start. Run
  [`myriarchd migrate`](../reference/cli/myriarchd_migrate.md) first, for example as a job before the update. It needs only the
  database settings, and `--check` changes nothing and tells the state by its exit code (0 ready, 3 migrations pending,
  4 incompatible).
- A database whose compatibility level is higher than the schema level of the binary is refused whatever the setting says. The error
  names the two ways out: run a newer release or restore a backup from before the upgrade.
- A database that is newer than the binary but still compatible starts with a warning.

## Collector chart

If you run the collector chart, upgrade it with `--version <version>` and its values file. Its pods restart once, because the chart
version and the updater image are part of the pod template. See [Install collectors with Helm](install-collector-helm.md).

## Hosts

Hosts keep working with the updater they have: server N supports the updater of its own minor version and of every patch of the
previous minor version, so upgrade the server first and the hosts afterwards ([Compatibility](../design/updater-protocol.md#compatibility)).
A host that you install or run again from server N gets updater N. To give a host the updater of the new release, run the installer of the new version
on it again; it brings the host to the requested state. It renders `/etc/myriarch/updater.yaml` from the template of the bundle
again, so local edits of that file are lost (`myriarch.env` keeps its other lines; its token line and the token file get the token of the command). In practice:

- Copy the install command again from the dialog *Add host* once every replica runs the new version. A server serves only the
  installer bundles of the release it runs, so a command that was copied before the update fails at the download with HTTP 404.
  The same happens to commands copied after the update when you then go back with `helm rollback`.
- The installer stops with `rollout_blocking` while a version rollout of the fleet is paused, failed or rolling back. Finish or
  abort that rollout, then run the command again.
- If you use a mirror, put the files of the new release under `install.bundleSourceBaseUrl` before the update, in the layout
  `<base>/v<version>/`: `checksums.txt`, `checksums.txt.sigstore.json` and the updater archives of the platforms in
  `install.platforms`. [Air-gapped installation](air-gapped.md) covers the rest of an installation without internet access.

## Going back

`helm rollback` works as long as the migrations since the version you go back to left the compatibility level alone. If one raised
it, the old binary refuses to start, and you restore the backup together with the old version.

A GitOps repository that uses an executor that the old version does not know is an invalid revision for it: the old version keeps
its previous snapshot and sets the sync state to `error`. v0.3.0 added the executor `gitops-pr`; before you roll back to v0.2.x,
remove the objects that use it from Git and finish or abort their rollouts.

Going back to v0.1.0 is not supported: it does not check the schema. Restore the backup of the database from before the upgrade.

## What CI tests

- The job `upgrade` of the workflow `e2e-kind` runs `hack/kind/upgrade.sh` (on pull requests that touch the probe or the chart,
  every night and on demand): it installs the signed server chart and image of the previous minor release on kind, creates fleets, agents
  and audited actions, upgrades to the chart and image of the commit with the same values, and compares fleets, assignments and the
  audit log and checks that the agents connect again ([hack/kind/README.md](../../hack/kind/README.md#upgrade-test)).
- The scenario `upgrade` of the workflow `host-e2e` installs a Linux host with the installer bundle of the previous release against
  the server of the commit and removes the cached file of the new collector archive (the record stays ready), so that the first
  download is a cold serve. The updater of the previous release then updates the
  collector (with a rollback and a retry), the install command runs again with the bundle of the commit, and the updater of the
  commit takes the step back to the Git target.
- The job `charts` of the workflow `e2e-kind` installs both charts and the production profile on two Kubernetes versions; it does not upgrade.
- The migrations are applied up and down in the tests of `internal/store/migrations`, and the headers of the migrations are checked
  against their effect on the compatibility level.

No test upgrades a Windows host. Check a host after you run the installer again, in the UI or with `myriarch-updater status`.

## From v0.1.0

The move from v0.1.0 has its own page: [Upgrade from v0.1.0 to v0.2.0](upgrade-to-v0-2-0.md).
