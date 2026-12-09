---
title: "Install with Docker Compose"
weight: 35
description: "Run the Myriarch server on one host with Docker Compose: PostgreSQL, TLS on the server itself, a Git source, secrets as files, upgrade and backup."
---

This guide runs `myriarchd serve` and PostgreSQL 17 on one host with the files in
[`deploy/compose/production`](../../deploy/compose/production/compose.yaml) (`compose.yaml` and `myriarchd.yaml`). The server terminates TLS itself, reads its secrets from files
and runs in a hardened container. It is the production setup for a single host; for Kubernetes use
[Install with Helm](install-helm.md). To try Myriarch first, use the [Docker Compose tutorial](../getting-started/docker-compose.md).

## What you get

- `postgres`: PostgreSQL 17, pinned by digest. The database port is not published; the data is in the volume `pgdata`.
- `myriarchd`: the release image `ghcr.io/myriarch/myriarch:${MYRIARCH_VERSION}` with the web UI, the REST API and the OpAMP
  endpoint on port 443 (the container listens on 8443). The metrics (port 9090) are not published.
- Both containers have a read-only root file system, no capabilities (PostgreSQL keeps the five that its entrypoint needs to
  start as root and drop to its user) and `no-new-privileges`. The data of the server (the Git clone and the artifact cache) is in the
  volume `myriarchd-data`.

You need Docker with Compose v2, a host name that your collectors and your browser resolve, a certificate for it, and a read-only
token for your Git repository over HTTPS (when you connect one). The ports and the firewall rules are in
[Network flows and firewall rules](network-and-firewall.md).

## Get the files

Put `compose.yaml` and `myriarchd.yaml` in one directory, for example `~/myriarch`, with the directory `secrets` next to them. Do not use
`/opt/myriarch`: a host installation on the same machine keeps its files there, and `install-linux.sh --uninstall` deletes that directory:

```bash
TAG=v0.4.0     # the release to install
BASE="https://raw.githubusercontent.com/myriarch/myriarch/${TAG}/deploy/compose/production"
mkdir -p ~/myriarch/secrets && cd ~/myriarch
curl -fsSLO "${BASE}/compose.yaml" && curl -fsSLO "${BASE}/myriarchd.yaml"
```

Edit `server.publicUrl` in `myriarchd.yaml`: it is the address that people and collectors use, exactly. The file validates before
you start anything, with the image (this path installs no `myriarchd` on the host):

```bash
docker run --rm -v "$PWD/myriarchd.yaml:/etc/myriarchd/myriarchd.yaml:ro" --entrypoint /usr/local/bin/myriarchd \
  "ghcr.io/myriarch/myriarch:${TAG#v}" config validate --config /etc/myriarchd/myriarchd.yaml --skip-files
```

## Create the secrets

Every secret is a file in `secrets`. The setup expects these files:

| File | Content |
|---|---|
| `postgres-password` | The password of the database user (PostgreSQL reads it as root). |
| `database-dsn` | The connection string of the server, with the same password. |
| `admin-password-hash` | The bcrypt hash of the password of the bootstrap admin. |
| `tls.crt` and `tls.key` | The certificate chain and the private key of the server. |
| `tls-ca.crt` | The CA of `tls.crt` (for a self-signed certificate, `tls.crt` itself). The health check of the container verifies the server with it, so the container is not healthy without it. |
| `git-token` | Only with a Git repository, see below. |
| `github-token` | Optional: a GitHub token for the release tracker, see [below](#optional-a-github-token-for-the-release-tracker). |

The files that the server reads have the mode `0400` and belong to the user `65532` of the
image. Create them with `umask 077`; the commands keep the values out of the shell history:

```bash
umask 077
openssl rand -hex 24 | tr -d '\n' > secrets/postgres-password
printf 'postgres://myriarch:%s@postgres:5432/myriarch?sslmode=disable' "$(cat secrets/postgres-password)" > secrets/database-dsn
read -rs -p 'Password of the admin (12 to 72 bytes): ' PW; echo
```

Run the next block after the password prompt has returned:

```bash
printf '%s' "$PW" | docker run --rm -i --entrypoint /usr/local/bin/myriarchd "ghcr.io/myriarch/myriarch:${TAG#v}" auth hash-password > secrets/admin-password-hash \
  || rm -f secrets/admin-password-hash
unset PW
```

The connection to the database stays on the private network of the project, so it needs no TLS.

The certificate must name the public host and `localhost` (the health check connects to `localhost`). With your own CA, put the
chain in `tls.crt`, the key in `tls.key` and the CA in `tls-ca.crt`. For a trial, a self-signed certificate does:

```bash
openssl req -x509 -newkey rsa:3072 -nodes -days 365 -subj "/CN=myriarch.example.com" \
  -addext "subjectAltName=DNS:myriarch.example.com,DNS:localhost" -keyout secrets/tls.key -out secrets/tls.crt
cp secrets/tls.crt secrets/tls-ca.crt
```

Then set the owner and mode. The two commands are one line, the only one of the block, so that the password prompt of `sudo` cannot take a line that you paste:

```bash
sudo chown 65532:65532 secrets/* && sudo chmod 0400 secrets/*
```

Run the next block after the `sudo` prompt has returned, and start:

```bash
export MYRIARCH_VERSION="${TAG#v}"      # no default: the file refuses to start without it
docker compose up -d
docker compose ps                        # myriarchd is "healthy" after a few seconds
```

Every start logs three configuration warnings, and they are expected with this setup: the bootstrap admin is the only login path
(the warning goes away once you add single sign-on), `server.trustedProxies` is empty (there is no proxy in front), and the
connection to the database uses `sslmode=disable` (it stays on the private network of the project).

Open `https://myriarch.example.com` and sign in as `admin`. Add your own addresses to your DNS or `hosts` file for a trial. The
bootstrap admin is the way in until you set up single sign-on and the way back if it breaks; see
[Authentication](authentication.md).

## Connect a Git repository

Git is the source of truth for blueprints, fleets and policies. Write the token into `secrets/git-token` (mode `0400`, owner
`65532`), then replace the block `gitops: enabled: false` in `myriarchd.yaml` by the commented block below it, with the address of
your repository, and restart with `docker compose up -d --wait --force-recreate myriarchd` (the server reads the file only at start, and Compose does not recreate a container for a changed bind-mounted file). The dialog **Connect repository** of the web UI generates the block and the command for your repository ([details](../concepts/gitops.md#connect-a-repository)). The web UI shows the state of the connection. The Git server must be
reachable over HTTPS from the host; a server with a private CA needs `outbound.caFile`, and a server on a private address needs
`outbound.allowedCidrs` (see the [production checklist](production-checklist.md)).

## Optional: a GitHub token for the release tracker

The server polls the GitHub API for new collector releases. GitHub allows 60 requests an hour for each address without a token.
All clients behind one address share these 60 requests, so behind a NAT, a proxy or on a CI runner they can be used up: the log
then shows `pausing release polling` with a reason that mentions the rate limit, and the server does not learn new versions until
the time in the log (see [Troubleshooting](troubleshooting.md#server-and-gitops)). A token raises the limit to 5,000 an hour. It needs read access to
public repositories and nothing else: a fine-grained token without any repository permission, or a classic token without scopes.
Write it into `secrets/github-token` with the same owner and mode as the other secrets (`65532`, `0400`). The first block asks
for the token without echo, so it does not reach the shell history; the variable has a name that `gh` and CI jobs do not set:

```bash
read -rs -p 'GitHub token (public repositories, read-only): ' RELEASES_TOKEN; echo
```

Then run the second block in its own paste. The `rm -f` lets you run it again for a new token:

```bash
rm -f secrets/github-token
(umask 077; printf '%s' "${RELEASES_TOKEN}" > secrets/github-token); unset RELEASES_TOKEN
sudo chown 65532:65532 secrets/github-token && sudo chmod 0400 secrets/github-token
```

Then replace the two commented lines `# releases:` and `#   tokenFile: ...` in `myriarchd.yaml` (above the block `gitops`) by

```yaml
releases:
  tokenFile: /etc/myriarchd/secrets/github-token
```

Run the `config validate` command of this page, then restart with `docker compose up -d --wait --force-recreate myriarchd`. The
server reads the token file on each request to GitHub, so a new token in the same file needs no restart. If the file is missing
or unreadable, the server logs `cannot read the GitHub token file (continuing unauthenticated)`.

## Renew the certificate

The server reads the certificate when it starts. Replace `tls.crt` and `tls.key` (and `tls-ca.crt` when the CA changes), keep the
owner and mode, and restart: `docker compose restart myriarchd`. Collectors reconnect by themselves.

## Upgrade

Read the changelog and [Upgrade myriarch](upgrade.md) first. Then:

```bash
export MYRIARCH_VERSION=<new version>
docker compose pull && docker compose up -d
```

The server applies the migrations of the new version at start (`database.migrateOnStart`). Take a [backup](#back-up) first. To go back, set
`MYRIARCH_VERSION` to the old version and run `docker compose up -d` (remove settings from `myriarchd.yaml` that the old version does
not know: it refuses unknown keys). The old image starts with a warning on a schema that is newer but still compatible. It refuses a
database whose compatibility level is higher than its schema level, and then going back means restoring the backup together with the
old version (see [Going back](upgrade.md#going-back)).

## Back up

All state of the server is in PostgreSQL. A backup contains secret material; see [Backup and restore](backup-restore.md).

```bash
docker compose exec -T postgres pg_dump -U myriarch -Fc myriarch > "myriarch-$(date +%F).dump"
```

Restore into an empty database with `pg_restore` and follow the checks in [Backup and restore](backup-restore.md). The volume
`myriarchd-data` holds only derived data (the Git clone and the artifact cache), which the server builds again; to keep it anyway:

```bash
docker run --rm -v myriarch_myriarchd-data:/data:ro -v "$PWD":/backup busybox tar czf /backup/myriarchd-data.tgz -C /data .
```

Keep `compose.yaml`, `myriarchd.yaml` and the `secrets` directory in your own backup, encrypted: the files are not in the database.

## What is not included

- High availability: one `myriarchd` and one database on one host. See [High availability](high-availability.md) for what a second
  replica needs; use the Helm chart for that.
- ACME or any certificate renewal: you provide the certificate and restart the server.
- A reverse proxy or load balancer. With one in front, the setup changes (`server.trustedProxies`, TLS at the proxy); the
  [production checklist](production-checklist.md) lists the settings.
- Monitoring: reach the metrics on port 9090 from another container of the project; see [Monitoring](monitoring.md).
- Hardening beyond these files: the host, the firewall and the Docker daemon are yours;
  [Network flows and firewall rules](network-and-firewall.md) lists the ports.
