---
title: "Air-gapped installation and artifact mirror"
weight: 80
description: "Serve collector packages from your own mirror, and run myriarch without internet access: images, installer bundles, Sigstore and the release tracker."
---

The first section is for installations that only lack direct access to GitHub. The sections after it add what a fully
air-gapped installation needs.

## Artifact mirror

`myriarchd` downloads the collector and the supervisor from `artifacts.sourceBaseUrl`. The default is the release download
page of the upstream project. An internal mirror (Artifactory as a remote repository, Nexus as a raw proxy, or a plain web
server) works if it copies the downloads one to one, in the layout `<sourceBaseUrl>/<tag>/<asset>`:

- The tag of a collector release is `v<version>`. The tag of a supervisor release is `cmd/opampsupervisor/v<version>`, with
  the slashes as they are in the URL.
- Beside every asset the mirror keeps `<asset>.sha256` and `<asset>.sigstore.json`. The server fetches only the per-asset `.sha256`
  (`artifacts.verify.requireChecksum`), so a release that has only a shared `checksums.txt` fails verification; this applies
  to collector releases before v0.158.0, and `minVersion` defaults to 0.120.0.
- Artifactory and Nexus serve this from the download URL of the upstream repository, with no URL template.

```yaml
artifacts:
  sourceBaseUrl: https://mirror.example.com/otelcol-releases/download
  sourceAuth:
    tokenFile: /etc/myriarch/secrets/mirror-token   # or username and passwordFile for basic authentication
```

The mirror needs no trust. `myriarchd` checks the SHA-256 of every artifact against the `.sha256` file and the Sigstore
bundle against the identity of the upstream release workflow, and pins the hash. A mirror that serves other bytes makes the
download fail. Production requires `https` for `artifacts.sourceBaseUrl`.

| Key | Default | Use |
|---|---|---|
| `artifacts.sourceAuth.tokenFile` | empty | Bearer token (Artifactory access token). Excludes the two keys below. |
| `artifacts.sourceAuth.username`, `passwordFile` | empty | Basic authentication (Nexus). Set both. |
| `artifacts.allowedRedirectHosts` | empty | Hosts that a download may be redirected to (exact name or `*.suffix`, https, at most 5 hops). The host of `sourceBaseUrl` is always allowed. While the list is empty, the GitHub asset hosts (`github.com`, `*.githubusercontent.com`) are allowed too; a non-empty list replaces them. The list applies to the collector downloads and the installer bundle downloads alike. List the blob store that your mirror redirects to, and include the GitHub asset hosts (`github.com` and `*.githubusercontent.com`) while any of them still comes from GitHub, for example the installer bundles from the default `install.bundleSourceBaseUrl`. |
| `artifacts.proxyUrl` | empty | Forward proxy for the artifact downloads, the installer bundle download and the Sigstore TUF client. |
| `artifacts.prefetchPlatforms` | empty | Platforms to download as soon as a target version is set, for example `linux/amd64`. The platforms of updater fleets are always added. |
| `artifacts.maxCacheBytes` | 20 GiB | Size of the cache per replica; the least recently used versions are evicted. |
| `artifacts.agentBaseUrls` | empty | Base URLs from which updaters download the packages, matched by the OpAMP endpoint of each updater. Without a match they download from `server.publicUrl`. |

The credentials of `sourceAuth` go only to the origin (scheme, host and port) of `sourceBaseUrl`, never to a redirect
target on another host, so a blob store behind the mirror must allow anonymous reads. Updaters and hosts installed from the
server (`--server`) never talk to the mirror: they get the verified files from `myriarchd`. A host installed on the manual path
downloads from the mirror itself (`--release-base-url`) and does not get these credentials
([Architecture](../architecture.md#artifact-cache-and-mirror-layout), [Updater protocol](../design/updater-protocol.md)).

## Installer bundles

A host that is installed from the server (`install-linux.sh --server`) gets the installer and `myriarch-updater` from the
release of the server itself. The server downloads these installer bundles from `install.bundleSourceBaseUrl`, default
`https://github.com/myriarch/myriarch/releases/download`, and serves only the bundles of the release that it runs.

Mirror them in the layout `<base>/v<version>/<asset>`:

- `checksums.txt` and `checksums.txt.sigstore.json`,
- the updater archive `myriarch-updater_<version>_<os>_<arch>.tar.gz` (Linux) or `.zip` (Windows) for every platform in
  `install.platforms` (default `linux/amd64`, `linux/arm64` and `windows/amd64`).

Do this before you [upgrade the server](upgrade.md): a server of a new release fetches its own bundles. The server verifies `checksums.txt`
against the identity of the release workflow whichever server the files come from, so edit nothing. The [mirror toolkit](../../contrib/enterprise-mirror/README.md)
publishes and verifies the releases of this project (it checks the upstream images as well) and copies the bundles in its `--keyless` mode; it does not build a mirror of the collector releases. Production requires `https`, and a server with `install.enabled` needs a non-empty
base URL.

## Images and charts

Pull the images into your registry and point the charts at it. The server chart (`deploy/helm/myriarch`) has `image.registry`,
`image.repository`, `image.tag` and `image.digest`. The collector chart (`deploy/helm/myriarch-collector`) has the same under
`images.updater`, `images.supervisor` and `images.collector`; the last two are the unchanged upstream images, whose tags and
digests are in the chart values. `global.imageRegistry` replaces the registry host of all of them, for example
`global.imageRegistry=registry.example.com`, and `imagePullSecrets` names the pull secret. The charts are OCI artifacts as
well: copy them with `helm pull oci://ghcr.io/myriarch/charts/myriarch --version <version>` and push them to your registry
(`helm push`), and the same for `myriarch-collector`. A repository that starts with a
host of its own is used unchanged. The [production profile](../../deploy/helm/myriarch/examples/production.yaml) is a full values file.

## Sigstore without internet

By default `myriarchd` fetches the Sigstore trusted root through TUF from `tuf-repo-cdn.sigstore.dev`. Two settings replace
that:

- `artifacts.verify.trustedRootFile`: a `trusted_root.json` that you fetched on a connected machine (for example with
  `myriarch-updater fetch-trusted-root --out trusted_root.json`). Verification then needs no network. Sigstore rotates its
  keys, so replace the file now and then.
- `artifacts.verify.tufRepositoryUrl`: the URL of a one-to-one mirror of the TUF repository. It is ignored when
  `trustedRootFile` is set. The mirror must not cache `timestamp.json` for long, and the requests use the same proxy, CA
  and `sourceAuth` settings as the other downloads.

The bundle holds the proof of the transparency log, so the check itself makes no other request
([Verify releases](../security/verify-releases.md#offline-and-behind-a-proxy)). Hosts that you install with the installer need the same
for their own checks: `--trusted-root` with that file.

## Release tracker

The release tracker polls the GitHub API for new collector releases and their changelogs (`releases.githubApiUrl`, default
`https://api.github.com`, and `releases.rawBaseUrl`, default `https://raw.githubusercontent.com`). It tells the server which
versions exist. For GitHub Enterprise set `releases.githubApiUrl: https://ghe.example.com/api/v3` and
`releases.rawBaseUrl: https://ghe.example.com/raw`; production requires `https` for both.

The tracker has no offline mode. Without it (`releases.enabled: false`, or no access to the GitHub API) no new release becomes
known. Version rollouts do not need it: the target version that Git sets for a fleet, and in the UI a version that
`spec.update.selection.versions` lists, are fetched from the mirror. The install plan for hosts installed from the server names
only tracked releases (`unknown_version` otherwise), and the server warns when `install.enabled` is on while `releases.enabled`
is off ([Version selection](../design/version-selection.md)). For new releases there, the server needs an API and a raw host of
its own that answer like GitHub. `releases.fixtureDir` reads recorded files and is meant for tests, not for
production.

## Outbound connections

- `outbound.caFile`: a PEM file with additional CAs for every outbound TLS connection (the mirror, TUF, Git, OIDC,
  webhooks). The server refuses to start if the file has no certificate.
- `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY` apply to every outbound HTTP(S) connection (not to Git over SSH and not to the
  database), except the artifact downloads, the installer bundle download and the Sigstore TUF client while `artifacts.proxyUrl`
  is set; those three use `artifacts.proxyUrl`.
- `outbound.allowedCidrs`: `myriarchd` refuses to connect to loopback, private (RFC 1918), shared (100.64.0.0/10), link-local,
  unique-local, multicast and reserved addresses, after name resolution and at every redirect. A mirror, a Git server or an
  AWX server on a private address needs its range here, for example `["192.0.2.0/24"]`. Through a proxy the address of the
  proxy is exempt, and the proxy applies its own policy.

All outbound connections are listed in the [security model](../security/model.md#outbound-connections); their ports and the matching
firewall rules are in [Network flows and firewall rules](network-and-firewall.md).
