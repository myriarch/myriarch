---
title: "First host in 15 minutes"
weight: 15
description: "Start the production Compose setup, connect your own GitOps repository and bring one Linux host into its fleet, with commands that CI runs."
---

This page takes you from nothing to one Linux host that runs a managed collector in its fleet, with the production setup of
[Install with Docker Compose](../operations/install-compose.md): PostgreSQL, TLS on the server itself, your own Git repository and secrets
as files. The goal is about 15 minutes. The job `first-host` of the workflow `host-e2e.yml` runs the commands of this page unchanged
on a fresh runner every night and reports the time it took in its summary. The steps that need a person (creating a repository, a token,
typing a password, clicking in the web UI) are replaced there by the calls that the web UI makes.

Until v0.4.0 is released, the files and the template of this page are not part of a release, and the 0.3.0 image has no *CA file on the host (optional)* field in the Add host dialog and no dialog *Connect repository*. To use the page now, take the files from the `main` branch (use `main` instead of `v${MYRIARCH_VERSION}` in the file URLs, `refs/heads/main` instead of `refs/tags/v${MYRIARCH_VERSION}` and `myriarch-main` instead of `myriarch-${MYRIARCH_VERSION}` in the template command) and set `MYRIARCH_VERSION=0.3.0` for the image (the files need no new key). With that image, use a certificate that the host already trusts, or put `secrets/tls-ca.crt` into the trust store of the host before Add host; the GitOps block of this page is written by hand anyway. Otherwise wait for v0.4.0.

To try Myriarch first, without a certificate and a repository, use the [Docker Compose tutorial](docker-compose.md). The server of that
tutorial is a development server and not a place for a real host.

## Before you start

You need Docker with Compose v2 on a Linux machine with systemd (it runs the server and, on this page, the host as well), `curl`,
`openssl`, `tar` and `git`, root access through `sudo`, and an empty repository on a Git server that the machine reaches over HTTPS. The
page names these values; set them in your shell:

| Variable | Value |
|---|---|
| `MYRIARCH_VERSION` | The release to install, without the `v` (for example `0.4.0`). It names the image and the files. |
| `MYRIARCH_HOST` | The name of the server, for example `myriarch.example.com`. The certificate and `server.publicUrl` carry it. |
| `MYRIARCH_ADMIN_PASSWORD` | The password of the bootstrap admin, 12 to 72 bytes. |
| `GITOPS_URL`, `GITOPS_BRANCH`, `GITOPS_PATH` | The address of your GitOps repository, its branch (`main`) and the directory of the objects (`config`). |

```bash
export MYRIARCH_VERSION=0.4.0 MYRIARCH_HOST=myriarch.example.com
export GITOPS_URL=https://git.example.com/platform/myriarch-gitops.git GITOPS_BRANCH=main GITOPS_PATH=config
mkdir -p ~/myriarch/secrets && cd ~/myriarch
```

Read the password in a block of its own (it is not exported and the secrets block unsets it):

```bash
read -rs -p 'Password of the admin: ' MYRIARCH_ADMIN_PASSWORD; echo
```

The name `MYRIARCH_HOST` must resolve to this machine for you and for the host: add it to your DNS or to `/etc/hosts`. All commands of the
sections up to the connection run in `~/myriarch`.

## Get the files

<!-- first-host: files -->
```bash
BASE="https://raw.githubusercontent.com/myriarch/myriarch/v${MYRIARCH_VERSION}/deploy/compose/production"
curl -fsSLO "${BASE}/compose.yaml" && curl -fsSLO "${BASE}/myriarchd.yaml"
```

`server.publicUrl` in `myriarchd.yaml` is the address that people and collectors use, exactly:

<!-- first-host: hostname -->
```bash
sed -i "s|https://myriarch.example.com|https://${MYRIARCH_HOST}|" myriarchd.yaml
```

## Create the certificate and the secrets

With your own CA, put the chain in `secrets/tls.crt`, the key in `secrets/tls.key` and the CA in `secrets/tls-ca.crt`. Otherwise a
self-signed certificate does for the first host (the host trusts it through the option *CA file on the host (optional)* of the Add host dialog):

<!-- first-host: certificate -->
```bash
umask 077
openssl req -x509 -newkey rsa:3072 -nodes -days 365 -subj "/CN=${MYRIARCH_HOST}" \
  -addext "subjectAltName=DNS:${MYRIARCH_HOST},DNS:localhost" -keyout secrets/tls.key -out secrets/tls.crt
cp secrets/tls.crt secrets/tls-ca.crt
```

The other secrets are files too: the password of the database and the connection string, and the hash of the admin password.

<!-- first-host: secrets -->
```bash
umask 077
openssl rand -hex 24 | tr -d '\n' > secrets/postgres-password
printf 'postgres://myriarch:%s@postgres:5432/myriarch?sslmode=disable' "$(cat secrets/postgres-password)" > secrets/database-dsn
printf '%s' "${MYRIARCH_ADMIN_PASSWORD}" | docker run --rm -i --entrypoint /usr/local/bin/myriarchd \
  "ghcr.io/myriarch/myriarch:${MYRIARCH_VERSION}" auth hash-password > secrets/admin-password-hash; rc=$?
unset MYRIARCH_ADMIN_PASSWORD
[ "${rc}" = 0 ] && sudo chown 65532:65532 secrets/* && sudo chmod 0400 secrets/*
```

## Start and sign in

<!-- first-host: start -->
```bash
docker compose up -d --wait
```

The command returns when both containers are healthy. Open `https://myriarch.example.com` (your `MYRIARCH_HOST`), accept the
certificate if it is self-signed, and sign in as `admin` with your password. The page *GitOps* shows "GitOps is off on this server", because no repository is
connected yet. The bootstrap admin is the way in until you set up [single sign-on](../operations/authentication.md).

## Put the template into your repository

The directory `gitops-template` of this repository is the starting point: three fleets (`linux-hosts`, `windows-hosts` and
`k8s-gateway`), one optional fleet `linux-hosts-awx` (for hosts with the label `update-via=awx`), blueprints and rollout policies. It is a subdirectory, so GitHub's "Use this template" cannot copy it. Clone your empty
repository, and from its root take the template from the release tag:

<!-- first-host: template -->
```bash
curl -fsSL "https://github.com/myriarch/myriarch/archive/refs/tags/v${MYRIARCH_VERSION}.tar.gz" | tar -xz --strip-components=2 "myriarch-${MYRIARCH_VERSION}/gitops-template"
```

```bash
git add -A && git commit -m "Start from the Myriarch template" && git push origin "${GITOPS_BRANCH}"
```

Read the [template README](../../gitops-template/README.md) for what the files do. Keep the repository private to your own people: it
describes your fleet.

## Connect the repository

Create a read-only token on your Git server (a deploy token or a fine-grained token with read access to this repository) and write it to
`secrets/git-token` in the directory `~/myriarch`:

```bash
read -rs -p 'Read-only token: ' GIT_TOKEN; echo
```

Write it in a block of its own, after the prompt has returned:

```bash
rm -f secrets/git-token
(umask 077; printf '%s' "${GIT_TOKEN}" > secrets/git-token); unset GIT_TOKEN
sudo chown 65532:65532 secrets/git-token && sudo chmod 0400 secrets/git-token
```

Then replace the `gitops` block of `myriarchd.yaml` (it is the last block of the file) by one that names your repository.
Instead of typing it, you can open *GitOps*, select *Connect repository* and choose *Docker Compose* in the dialog *Connect a Git
repository*: it generates the block and the commands for the token from your repository URL, in your browser, and sends nothing to the
server. By hand:

<!-- first-host: connect -->
```bash
sed -i '/^gitops:/,$d' myriarchd.yaml
cat >> myriarchd.yaml <<EOF
gitops:
  enabled: true
  repoUrl: ${GITOPS_URL}
  branch: ${GITOPS_BRANCH}
  path: ${GITOPS_PATH}
  cloneDir: /var/lib/myriarchd/gitops
EOF
```

A repository that needs the token also gets its `auth` lines. A public repository needs none. `username` is the user name of the
GitLab deploy token (`gitlab+deploy-token-N`, unless you chose another name when you created it); a GitHub fine-grained token accepts
any name:

```bash
cat >> myriarchd.yaml <<'EOF'
  auth:
    username: git-deploy-user
    tokenFile: /etc/myriarchd/secrets/git-token
EOF
```

Start the server with the new file. The page *GitOps* shows the state of the connection, and *Fleets* lists the fleets of the template:

<!-- first-host: restart -->
```bash
docker compose up -d --wait --force-recreate myriarchd
```

If the state is not `ok`, the page [Troubleshooting](../operations/troubleshooting.md#gitops-fetch-errors) names the next step for each error.

## Add the host

Open *Agents* and select *Add host*. Choose Linux, enter a site ID, keep the site type `datacenter` (the fleet `linux-hosts` selects
it), name the fleet `linux-hosts` and enter the absolute path of `secrets/tls-ca.crt` in *CA file on the host (optional)* (on another machine,
copy the file there first). Create a token in the dialog, select *Show commands*, copy the command and run it in a terminal on the
host. It downloads the installer of the server, checks its SHA-256, installs the supervisor, the collector and the updater as systemd
services and starts them. The dialog and the command are described in [Connect a host](../tasks/connect-a-host.md#the-quick-way-the-dialog-add-host).

Within a minute the host appears under *Agents*, connected and healthy, in the fleet `linux-hosts`, with the collector version
of the fleet. That is the end of the path: the host is managed.

## Next

- Change something in Git and watch it reach the host: [Roll out a configuration change](../tasks/roll-out-a-config-change.md).
- Update the collector from the UI: [Roll out a collector version](../tasks/roll-out-a-collector-version.md).
- Before real hosts: [production checklist](../operations/production-checklist.md), [Backup and restore](../operations/backup-restore.md).
