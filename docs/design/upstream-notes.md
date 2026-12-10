---
title: "Upstream notes"
weight: 40
description: "Verified facts about third-party software that the design relies on, each with a public source and a date."
---

Facts about third-party software that the design relies on. Each item names a public source. The versions reviewed are
the OpAMP Supervisor and collector 0.162.0, opamp-go 0.25.0, sigstore-go 1.3.0, the OpenTelemetry Operator 0.160.0 and
embedded-postgres 1.34.0. The review of the release assets and the supervisor was done on 2026-10-06 against real
binaries and the public release pages. The restart behaviour of the supervisor and the identity and modes of the OpAMP
Bridge were reviewed on 2026-10-15 in the sources of tagged releases and of the main branches; the sources were read, never
built or run. Upstream may change these details; the dated status at the end shows what was rechecked last.

## Supervisor limits

Sources: the [supervisor README](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/main/cmd/opampsupervisor/README.md),
its [specification](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/main/cmd/opampsupervisor/specification/README.md)
and the [config schema in the source](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/v0.162.0/cmd/opampsupervisor/supervisor/config/config.go).
Stability is alpha ([metadata.yaml](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/v0.162.0/cmd/opampsupervisor/metadata.yaml)).

### No binary updates

The supervisor can manage configuration, health, restart and component inventory, but it cannot replace the collector
binary. The configuration accepts `accepts_packages`, but the package manager in the supervisor returns "unsupported" at
run time ([packages.go](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/v0.162.0/cmd/opampsupervisor/supervisor/packages.go)).
The work is tracked in issue [#47272](https://github.com/open-telemetry/opentelemetry-collector-contrib/issues/47272).
That is why `myriarch-updater` exists. The upstream draft for the future feature offers exactly one package with an empty
name, a top-level type, a version such as `v0.135.0`, an archive URL, a SHA-256 content hash and a signature made of a
certificate and a signature value; the cosign identity is the issuer `https://token.actions.githubusercontent.com` and a
subject pattern for the `base-release.yaml` workflow. myriarchd follows the shape of that draft, but sends a Sigstore
bundle as signature because the releases no longer publish a separate certificate and signature (see below).

### Configuration keys that matter

| Area | Keys and notes |
|---|---|
| Server | `server.endpoint` (`ws`, `wss`, `http`, `https`), `server.headers` (values can use `${env:VAR}`, so a token comes from the service environment), `server.tls` (CA file, client certificate, and so on). |
| Capabilities | `accepts_remote_config` and `reports_available_components` default to `false` and must be enabled. Also `accepts_restart_command`, `reports_effective_config`, `reports_health`, `reports_heartbeat`. `accepts_opamp_connection_settings` should stay off (see below). `reports_remote_config` is deprecated: from 0.163.0 the supervisor refuses to start when it is `true`; 0.166.0 removes it, and a configuration that sets it no longer loads ([#49763](https://github.com/open-telemetry/opentelemetry-collector-contrib/pull/49763)). Myriarch never renders it. |
| Agent | `agent.executable` (required, read when the supervisor starts), `config_apply_timeout`, `bootstrap_timeout`, `validate_config` (runs `validate` before applying), `automatic_config_rollback` (keeps the last working remote config; off by default according to the supervisor README, read on 2026-10-22), `startup_fallback_configs`, `passthrough_logs` (collector logs to stdout instead of a file in the storage directory), `instance_id` (only used when no state file exists), `description.non_identifying_attributes`, `config_files`, `args`, `env`. |
| Storage | `storage.directory` holds `persistent_state.yaml`, the merged `effective.yaml` and the last-config files. |
| Health | `healthcheck.endpoint` serves `/health` and only checks the supervisor, not the collector. |
| Packages | `agent.package` (binary name, verifier type) exists as scaffolding; only an empty verifier type is valid today. |

The specification still describes `run_as` and `access_dirs`; the code has neither.

### Remote configuration handling

- The supervisor merges, in order, its own telemetry config, local `config_files`, the injected extension config and the
  remote config, so the remote config wins over local files. Remote `config_map` entries are merged sorted by key, with
  the empty key last.
- An empty `config_map` with `accepts_remote_config: true` activates a no-op pipeline: the collector is not started and
  `APPLIED` is reported. A server must never send an empty map.
- The status sequence: an unchanged result is `APPLIED` at once. Otherwise `APPLYING`, then after
  `config_apply_timeout` either `APPLIED` (collector healthy) or `FAILED` (timeout, or a crash while applying). With
  `automatic_config_rollback` the supervisor reports `FAILED` for the new hash and then `APPLIED` for the old hash. That
  `APPLIED` is not stored in `persistent_state.yaml` (`reportActiveConfigStatus`, `shouldReportLastWorkingRemoteConfigStatus`).
  When the last working configuration has the same hash as the one that failed (the failure did not come from the
  configuration, for example a crash of a new collector version), the `APPLIED` is for that hash and is stored.
- A collector that exits while the apply timer runs ends the apply at once. The supervisor logs "Agent crashed during config
  application, reporting FAILED status", reports `FAILED` with "Agent exited unexpectedly with exit code N while applying
  configuration", followed by a line `Collector log tail:` and the tail when it has one (`runAgentProcess`,
  `appendCollectorCrashDetails`), and restores the last working configuration, unless the supervisor already runs the restored one
  (`usingLastWorkingRemoteConfig`); a last working configuration with the same hash as the one that crashed is restored
  once and crashes again.
- With `automatic_config_rollback`, every start composes the configuration through `loadAndWriteInitialMergedConfig` and
  `remoteConfigForStartup`: a stored `FAILED` for the last received hash makes the supervisor start with the last working
  configuration, and only when one exists. With `startup_fallback_configs`, the first connection after every start also arms
  the apply timer: `onConnect` composes the configuration, signals a new configuration and restarts the collector. After
  `config_apply_timeout` the supervisor reports `APPLIED` or `FAILED` for the active configuration. Without
  `startup_fallback_configs`, no apply timer is armed at start. The templates of this project set it. Checked on 2026-12-10 in
  the sources of v0.162.0, v0.165.0 and v0.166.0, not run; the three versions agree.
- The result is written to `effective.yaml` and the collector is restarted (or reloaded with SIGHUP when configured).
- The effective configuration that the collector reports is expanded (environment references resolved), includes default
  values and shows opaque values as `[REDACTED]`. "In sync" must therefore be decided by hash and not by text comparison.
- The supervisor first reports its own effective configuration with an empty content type, then the collector reports
  its configuration as YAML.
- Connection settings offered by a server are kept only in memory, and without a certificate in the offer the supervisor
  disables TLS verification up to 0.164.x ([source](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/v0.162.0/cmd/opampsupervisor/supervisor/supervisor.go)).
  From 0.165.0 it no longer does (seen in the source of v0.165.0 compared with v0.162.0, not in the release notes); the
  settings are still kept only in memory. myriarchd therefore never sends connection settings. The heartbeat interval is 30 seconds by default.

### Restart while a remote config is applying

Reviewed on 2026-10-15 in `cmd/opampsupervisor` at the tags v0.162.0 (commit `ae8c507`) and v0.163.0 (commit `df849b5`)
and on main (commit `d810415`). The functions named below are identical at the three revisions. Nothing was run.

**From supervisor 0.166.0 the behaviour differs** (upstream
[#52300](https://github.com/open-telemetry/opentelemetry-collector-contrib/pull/52300), listed as a bug fix in the release
notes of v0.166.0; checked on 2026-12-09 in the release notes and in `supervisor.go` at v0.166.0, not run). After a restart
the supervisor reports a stored `APPLYING` status as `FAILED` with the original hash and the message "Remote configuration
application was interrupted by a Supervisor restart"; with `automatic_config_rollback` it runs the last working
configuration. The list below describes 0.162.0 and 0.163.0. With a 0.166.0 supervisor, a restart (a reboot of the host, for
example) during an apply therefore ends as `FAILED` for that hash. From v0.5.0 the server offers that hash once more, once
per agent and hash, and marks it failed only when the same hash is interrupted a second time
([Server behaviour](opamp-server.md#supervisor-restart-during-an-apply)); the stale-`APPLYING` re-offer of
[Server behaviour](opamp-server.md#stale-applying-after-a-reconnect) never applies to it. Servers of v0.4.x mark the hash
failed at the first report, and a rollout target of that host fails until an operator retries the failed targets. The
collector keeps its last working configuration. Hosts of v0.4.0
keep the supervisor of the version they were installed with (the fleet target at that time; 0.162.0 for `install-linux.sh`
without a server), because the updater replaces only the collector, so both behaviours occur in the field. The restart can be
a reboot or the supervisor restart of a version update.

- **The status survives a restart.** Every remote config status that the supervisor reports is first written to
  `persistent_state.yaml` (`last_remote_config_status`: the status, the hash in hexadecimal and the error message), see
  [persistence.go](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/v0.162.0/cmd/opampsupervisor/supervisor/persistence.go)
  and `saveAndReportConfigStatus` in [supervisor.go](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/v0.162.0/cmd/opampsupervisor/supervisor/supervisor.go).
  When the supervisor starts, it hands the stored status to the OpAMP client (`StartSettings.RemoteConfigStatus`).
- **It is reported again, `APPLYING` included.** The client of opamp-go v0.25.0 puts that status into its first message
  and into the reply to a `ReportFullState` request, which a server sends after a reconnect
  ([clientcommon.go](https://github.com/open-telemetry/opamp-go/blob/v0.25.0/client/internal/clientcommon.go), `PrepareFirstMessage`;
  [receivedprocessor.go](https://github.com/open-telemetry/opamp-go/blob/v0.25.0/client/internal/receivedprocessor.go), `rcvFlags`).
  Apart from those two cases the client sends the status only when it changes (`SetRemoteConfigStatus`); heartbeats do not
  repeat it.
- **Without `startup_fallback_configs`, nothing ends the apply after a restart.** The timer that turns `APPLYING` into `APPLIED` or `FAILED` after
  `config_apply_timeout` lives in memory and is armed only when a configuration change is signalled while the supervisor
  runs, for example by a remote config that changes the merged configuration (`runAgentProcess`, `onMessage`). After a
  restart the supervisor loads the last received remote config from its storage directory
  (`loadAndWriteInitialMergedConfig`, `loadRemoteConfig`), composes the merged configuration and starts the collector with
  it, but it arms no timer for the stored status. The status stays `APPLYING` until the next remote config message arrives
  or the collector cannot be started (then `FAILED`). With `startup_fallback_configs`, as in the templates of this project, the
  timer of the first connection ends it after `config_apply_timeout` (see
  [Remote configuration handling](#remote-configuration-handling)).
- **The same hash ends it at once.** A remote config with a hash the supervisor has stored is processed like any other
  message (`processRemoteConfigMessage`, no deduplication in the client either). The supervisor composes the merged
  configuration; when the text equals the one composed at start (`composeMergedConfig`), it reports `APPLIED` immediately,
  does not report `APPLYING` and does not restart the collector. A different result reports `APPLYING` and follows the
  normal sequence. If an apply is genuinely still running (a reconnect without a restart), the repeated message also
  yields `APPLIED` at once, because the merged configuration was stored when the first message arrived; the timer of the
  first message still runs and reports `FAILED` when the collector is not healthy by then. With
  `automatic_config_rollback` that early `APPLIED` also records the configuration as the last working one
  (`saveAndReportConfigStatus`), which weakens the rollback of a configuration that turns out unhealthy.
- **Timing defaults.** `config_apply_timeout` is 5 seconds in the supervisor defaults
  ([config.go](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/v0.162.0/cmd/opampsupervisor/supervisor/config/config.go)),
  30 seconds in the templates of this project. Heartbeats are on by default (`reports_heartbeat`) with an interval of 30
  seconds (`heartbeatIntervalSeconds` in `supervisor.go`). A server that wants to act on a stale `APPLYING` therefore
  sees its chance with the next message of the connection, usually within 30 seconds.

Consequence for the design: a server that waits for `APPLIED` after an offer can see a supervisor without
`startup_fallback_configs` that restarted in between report `APPLYING` for the same hash, unchanged, for as long as nobody offers a configuration again. Offering the same
configuration once more is safe for the supervisor. The rule that the server applies is in
[Server behaviour](opamp-server.md).

### Identity and reported attributes

- `persistent_state.yaml` in the storage directory holds `instance_id` and the last remote config status. It is created at
  the first start (a UUIDv7, or `agent.instance_id`). `myriarch-updater` reads `instance_id` to link itself to the collector.
- At bootstrap the supervisor starts the collector briefly with a no-op configuration and the injected OpAMP extension to
  learn the agent description and the available components, then overlays `agent.description`.
- The extension reports identifying `service.name` (the binary name, for example `otelcol-contrib`), `service.version`
  (without a leading `v`, for example `0.162.0`) and `service.instance.id`; and non-identifying `os.type`, `host.arch`,
  `host.name` and `os.description`. Available components are a map from component kind to type, each with the Go module
  and version in metadata, and a hash. Source: [opampextension](https://github.com/open-telemetry/opentelemetry-collector-contrib/tree/v0.162.0/extension/opampextension).
- Observed behaviour with a real supervisor: the first message has sequence 0 with a description and capabilities;
  restart arrives as a separate command message; health goes through `StatusStopping`, `StatusStarting` and `StatusOK`;
  heartbeats are empty messages.

### Windows and packaging

- On Windows the supervisor runs as a service ([main_windows.go](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/v0.162.0/cmd/opampsupervisor/main_windows.go))
  and falls back to console mode.
- The supervisor has its own release with bare binaries (Linux amd64, arm64 and ppc64le, macOS, Windows `.exe`), deb and
  rpm packages, a Windows MSI for 64-bit Intel only (service `opampsupervisor`, start type manual, no ready-made
  configuration) and a container image without any collector.

## Release assets and signatures

Source repository: [open-telemetry/opentelemetry-collector-releases](https://github.com/open-telemetry/opentelemetry-collector-releases);
tag and release process in [docs/release.md](https://github.com/open-telemetry/opentelemetry-collector-releases/blob/main/docs/release.md).

### Tags and releases

- One tag `v0.X.Y` produces one GitHub release for all distributions (`otelcol`, `otelcol-contrib`, `otelcol-otlp`,
  `otelcol-prometheus`, `otelcol-k8s`, `otelcol-ebpf-profiler`).
- The supervisor has its own release under the tag `cmd/opampsupervisor/v0.X.Y` (the builder likewise under
  `cmd/builder/`). It is not marked as the latest release.
- Other tag forms exist: patch releases of the repository and nightly tags such as `v0.163.0-nightly.202610060221`,
  which have no public release. Filters used by myriarchd: `^v0\.\d+\.\d+$` and `^cmd/opampsupervisor/v0\.\d+\.\d+$`.
- Asset names carry the version without `v`. Downloads redirect to a release asset host.
- The repository warns that tags may change to fix release problems, and the release tooling replaces existing
  artifacts. Treat releases as mutable: pin the SHA-256 at the first verification.

### Asset names and platforms

Archive name pattern for the contrib distribution: `otelcol-contrib_<version>_<os>_<arch>.tar.gz`, defined by the
[goreleaser configuration](https://github.com/open-telemetry/opentelemetry-collector-releases/blob/main/distributions/otelcol-contrib/.goreleaser.yaml).
Windows archives are `.tar.gz` as well (not `.zip`). The archive contains the executable and a README at its root, with no
subdirectory. Platforms of the archives at 0.162.0: aix_ppc64, darwin_amd64, darwin_arm64, linux_386, linux_amd64,
linux_arm64, linux_armv7, linux_ppc64le, linux_riscv64, linux_s390x, windows_386, windows_amd64, windows_arm64. Linux has
deb and rpm packages and Windows has MSI installers. Supervisor binaries are named
`opampsupervisor_<version>_<os>_<arch>` (with `.exe` on Windows) and are not archived; see its
[goreleaser configuration](https://github.com/open-telemetry/opentelemetry-collector-releases/blob/main/cmd/opampsupervisor/.goreleaser.yaml).
A linux_amd64 contrib archive is about 112 MB (about 407 MB unpacked), which matters for fleet-wide updates.

### Checksums

Since release 0.158.0 there is one checksum file per asset, `<asset>.sha256`, containing exactly 64 hex characters with no
file name and no trailing newline. It equals the `digest` field of the GitHub API for that asset. Releases up to 0.157.0
used shared checksum lists plus detached signatures and certificates. Reason and date are in the repository's
[CHANGELOG](https://github.com/open-telemetry/opentelemetry-collector-releases/blob/main/CHANGELOG.md).

### Signatures

- Every asset, including the checksum files, is signed keyless with cosign. The signature is a Sigstore bundle
  `<asset>.sigstore.json`; there are no `.sig` or `.pem` files from 0.158.0 on.
- A bundle (media type `application/vnd.dev.sigstore.bundle.v0.3+json`) contains a message signature with the SHA-256
  digest, a short-lived Fulcio certificate, a transparency log entry with an inclusion proof, and an RFC 3161 timestamp.
- Certificate identity (the subject alternative name) and issuer:

| Artifact | Identity | Issuer |
|---|---|---|
| collector archives | `https://github.com/open-telemetry/opentelemetry-collector-releases/.github/workflows/base-release.yaml@refs/tags/v<version>` | `https://token.actions.githubusercontent.com` |
| supervisor binaries | `https://github.com/open-telemetry/opentelemetry-collector-releases/.github/workflows/base-binary-release.yaml@refs/tags/v<version>` | `https://token.actions.githubusercontent.com` |

  The supervisor identity ends in `refs/tags/v<version>`, not in `refs/tags/cmd/opampsupervisor/v<version>`, because the
  workflow runs on the plain version tag.

- Anchored patterns used by myriarchd and the updater:
  `^https://github\.com/open-telemetry/opentelemetry-collector-releases/\.github/workflows/base-release\.yaml@refs/tags/v[0-9]+\.[0-9]+\.[0-9]+$`
  for collector archives, and the same with `base-(binary-)?release` when supervisor binaries are accepted as well. Besides
  the pattern, verification requires that the tag matches the version being installed.
- Verification by hand with cosign 3: `cosign verify-blob --bundle <asset>.sigstore.json --certificate-identity <identity>
  --certificate-oidc-issuer <issuer> <asset>`. The project documents only the image verification command; the blob
  command is derived and was confirmed to work. For a network-free check add `--trusted-root trusted_root.json`.
- Verifying the signature of the `.sha256` file plus checking the digest is equivalent to verifying the archive
  signature and avoids reading a 112 MB file twice on the server.
- Legacy detached signatures (before 0.158.0) cannot be verified offline because they contain no transparency log entry
  and no timestamp. myriarchd supports only bundles.

### Packages and what they install

- The contrib MSI installs a Windows service named `otelcol-contrib` that starts immediately. The supervisor MSI installs
  a service `opampsupervisor` with manual start. Both would run a collector next to each other; the MSI of different
  distributions even replaces each other through a shared upgrade code. See the
  [collector installer template](https://github.com/open-telemetry/opentelemetry-collector-releases/blob/main/cmd/msi-generator/windows-installer.wxs.tmpl)
  and the [supervisor installer](https://github.com/open-telemetry/opentelemetry-collector-releases/blob/main/cmd/opampsupervisor/windows-installer.wxs).
- The contrib deb ships a default configuration and its post-install script enables and starts the `otelcol-contrib`
  service at once. The supervisor deb enables its service only when its configuration file exists. Since 0.157.0 the rpm
  packages no longer start or enable services on install. Therefore myriarchd's installers use the `.tar.gz` archives.

### Container images

- Collector images: `otel/opentelemetry-collector-contrib:<version>` and the same name under
  `ghcr.io/open-telemetry/opentelemetry-collector-releases/`. Multi-architecture lists exist for Linux; Windows images have
  separate tags. The image is `FROM scratch` with the executable and a default configuration.
- The supervisor image has its own name (`opentelemetry-collector-opampsupervisor`), is based on a small Linux
  distribution, and contains only the supervisor binary. There is no official image that combines supervisor and
  collector: operators build one (copy the collector binary from the collector image into the supervisor image), and
  should keep both on the same version.
- Image signatures are cosign references. On 2026-10-06 the documented verification passed for several contrib tags but
  failed for the multi-architecture list of 0.162.0 (re-signed manually after a manifest repair), and supervisor images
  carried no signatures. Do not assume that image signature checks are reliable for every tag.

## Kubernetes options

Sources: the OpenTelemetry Operator [v0.160.0](https://github.com/open-telemetry/opentelemetry-operator/tree/v0.160.0)
and its [OpAMP Bridge](https://github.com/open-telemetry/opentelemetry-operator/tree/v0.160.0/cmd/operator-opamp-bridge).

### Option a: supervisor and collector in one pod

- No official chart or operator mode runs the supervisor. The Helm chart for the collector always starts the collector
  with its own config argument, and the operator never injects the OpAMP extension or a supervisor. A custom image and
  small manifests are needed.
- Mapping of volumes: supervisor config from a ConfigMap, token and certificates from a Secret, and the storage
  directory on a host path (one agent per node) or a persistent volume (stateful workloads). With an ephemeral directory
  every pod start produces a new instance UID unless `agent.instance_id` is fixed.
- Set `passthrough_logs: true`. The collector inherits the container environment, so downward API variables work.
- The supervisor survives collector crashes by restarting the collector inside the container and reports it as
  unhealthy; Kubernetes does not see a container restart.
- Updating the version means changing the image, which restarts the pod.

### Option b: Operator with the OpAMP Bridge

- The bridge is a separate deployment created from an `OpAMPBridge` resource (or a Helm value). It speaks OpAMP as one
  agent per bridge process, not per collector. Its instance UID is new at every start, so a server must recognize it by
  an attribute such as a cluster name.
- It reports as effective configuration one entry per managed collector custom resource, keyed `<namespace>/<name>`, with
  the complete resource as YAML. Selection is by labels (`opentelemetry.io/opamp-reporting` for reporting only,
  `opentelemetry.io/opamp-managed` for management).
- Remote configuration uses the same format. For each key the bridge creates or updates the custom resource; an update
  replaces the entire `spec` and keeps only the metadata. A key that was applied earlier and is missing from a later
  message causes the bridge to delete the resource. If one entry fails, the overall status is `FAILED` while the others
  remain applied.
- The component allowlist checks only receivers, processors and exporters, not extensions, connectors or other spec
  fields such as image, environment or volumes. Its role needs broad rights on collector resources.
- Health is a tree of the bridge, each resource and its pods, based on pod phase. A pod in a crash loop is usually still
  in phase `Running`. Component-level health is available only through the bridge's proxy, which accepts connections from
  collectors that carry the OpAMP extension.
- A restart command triggers a rollout restart of the workloads of the collector resources the bridge lists (managed and
  reporting-only ones, sidecars excepted), and only when the capability `AcceptsRestartCommand` is configured. Packages,
  connection settings and available components are not implemented, although the bridge reports the capabilities it is
  configured with.
- A standalone mode (since operator 0.154.0) works without the operator: one client per configured workload with a stable
  identity, config stored in ConfigMaps and followed by a rollout restart.
- Changing the version through the bridge is only possible indirectly: because the whole `spec` is replaced, a server can
  set `spec.image`. Without `spec.image` the operator's default image is used, and a default image of the operator is
  the core distribution, which lacks the OpAMP extension.

### OpAMP Bridge: identity, modes and remote config

Reviewed on 2026-10-15 in `cmd/operator-opamp-bridge` of the OpenTelemetry Operator at the tags v0.160.0 (commit `c7cc68b`)
and v0.161.0 (commit `f3bd366`, 2026-10-13) and on main (commit `043085a`, 2026-10-14). Apart from tests, the Bridge
sources of v0.161.0 and main are identical. Version 0.160.0 differs only in the use of the cluster UID in the standalone
mode (the instance UID, the attribute `k8s.cluster.uid` and the permission to read it) and in the example RBAC manifest.
No Bridge was run.

**To confirm at the release tag.** These facts come from reading source code, not from a running Bridge. Read them again
at the tag of the Operator release that is current when a myriarch release documents support for Bridges, and whenever a
detection rule changes. A test with a real Bridge on a cluster is planned for later.

Files read, all in `cmd/operator-opamp-bridge/` at v0.161.0: [main.go](https://github.com/open-telemetry/opentelemetry-operator/blob/v0.161.0/cmd/operator-opamp-bridge/main.go),
[internal/config/config.go](https://github.com/open-telemetry/opentelemetry-operator/blob/v0.161.0/cmd/operator-opamp-bridge/internal/config/config.go), [internal/agent/agent.go](https://github.com/open-telemetry/opentelemetry-operator/blob/v0.161.0/cmd/operator-opamp-bridge/internal/agent/agent.go),
[internal/operator/client.go](https://github.com/open-telemetry/opentelemetry-operator/blob/v0.161.0/cmd/operator-opamp-bridge/internal/operator/client.go),
[internal/operator/crd_instance.go](https://github.com/open-telemetry/opentelemetry-operator/blob/v0.161.0/cmd/operator-opamp-bridge/internal/operator/crd_instance.go) and
[internal/standalone/client.go](https://github.com/open-telemetry/opentelemetry-operator/blob/v0.161.0/cmd/operator-opamp-bridge/internal/standalone/client.go).

| | Operator mode (the default) | Standalone mode (`mode: standalone`) |
|---|---|---|
| OpAMP clients | One for the whole Bridge, plus a proxy server that collectors with the OpAMP extension can connect to (`main.go`). | One for every entry of `standalone.agents` (`main.go`). |
| `service.name` | `io.opentelemetry.operator-opamp-bridge`. | The name of the workload (`workloadRef.name`). Only a workload named `opamp-bridge` gets the constant (`GetAgentType` in `internal/config/config.go`). |
| `service.instance.id` | A new UUIDv7 at every start. | Stable: a name-based UUID over cluster UID, namespace, workload kind, workload name and agent type. Before 0.161.0 without the cluster UID. |
| Other identifying attribute | `service.version`, the version of the Bridge. | The same. |
| Non-identifying attributes | `os.family`, `host.name` (the host name of the Bridge pod), `opentelemetry.io/opamp.bridge.mode` = `operator` (since 0.157.0) and the configured `description.non_identifying_attributes`. | `os.family`, `host.name` (the workload name), `opentelemetry.io/opamp.bridge.mode` = `standalone` (since 0.157.0), `k8s.namespace.name`, `k8s.workload.name`, `k8s.workload.type`, `opentelemetry.io/agent.type`, `k8s.cluster.uid` (since 0.161.0) and the configured attributes of the Bridge and of the entry. |
| Keys of the config map | `<namespace>/<name>` for every OpenTelemetryCollector resource; the value is the complete resource as YAML. The effective config also holds one entry per collector connected to the proxy, keyed by its instance UID (`internal/agent/agent.go`, `internal/operator/crd_instance.go`). | The name of a config entry of the agent; the value is a collector configuration (`internal/standalone/client.go`). |
| Applying a remote config | Creates or updates the resource, only if it carries `opentelemetry.io/opamp-managed` with `true` or the name of the Bridge and not `opentelemetry.io/opamp-reporting: true`. An update replaces everything except the metadata. **Deletes the resource of every key that was applied earlier and is missing from the message.** An entry whose key is not `<namespace>/<name>` is rejected (`invalid key`), and the deletion still runs (`applyRemoteConfig` in `internal/agent/agent.go`, `internal/operator/client.go`). | Rejects a name that the agent has no entry for, validates the value as a collector configuration, writes it into the configured key of an existing ConfigMap (it never creates one) and restarts the workload. Deleting is not supported: a missing key is an error and nothing is deleted. |
| Restart command | Rollout restart of the workloads of all listed collector resources, only with the capability `AcceptsRestartCommand`. | Rollout restart of the one workload, with the same capability. |

- **Deletion in operator mode.** The set of applied keys starts from the managed resources in the cluster
  (`rebuildAppliedKeys` at start) and grows with every key that is applied. A message that lacks one of these keys deletes
  its resource. A message with the single entry `myriarch.yaml`, which is not a `<namespace>/<name>` key, is therefore
  rejected as an entry and still deletes the resources of all managed collectors.
- **The mode attribute cannot be overridden by configuration.** It is written after the configured attributes
  (`nonIdentifyingAttributes` in `internal/config/config.go`). Any other OpAMP agent can still send it, and all other
  attributes are chosen by whoever configures the Bridge.
- **Status.** The Bridge reports `APPLIED` or `FAILED`, never `APPLYING`, keeps the status in memory only and skips a message
  whose hash equals the last one it handled (`onMessage` in `internal/agent/agent.go`). The restart behaviour described for
  the supervisor does not apply to it.
- **Capabilities are configuration.** The `capabilities` map of the Bridge (the field `spec.capabilities` of the OpAMPBridge
  resource) decides what it reports; a Bridge accepts remote config only if `AcceptsRemoteConfig` is set. The heartbeat
  interval is 30 seconds by default.
- **History of the identifying facts.** The service name constant exists since the Bridge was added in January 2023
  ([#1339](https://github.com/open-telemetry/opentelemetry-operator/pull/1339)). The standalone mode, with the workload name
  as `service.name`, first shipped in 0.154.0 ([#4986](https://github.com/open-telemetry/opentelemetry-operator/pull/4986)),
  the mode attribute in 0.157.0 ([#5424](https://github.com/open-telemetry/opentelemetry-operator/pull/5424)). A standalone
  client of a release before 0.157.0 therefore reports neither a recognisable name nor the attribute.

- **Coexistence with the Operator.** The Operator and its Bridge stay the owner of the `OpenTelemetryCollector` resources.
  Until a managing integration exists, myriarch recognises the Bridge, shows it read-only and sends it nothing that
  changes a resource: no remote config in operator mode (with or without `spec.bridge.manage`), no restart command, no
  version rollout. Versions change through `spec.image` in the deployment repository; the `gitops-pr` executor does not cover Bridge
  agents. Image rollouts through `spec.image` are part of the Operator integration on the [roadmap](../../ROADMAP.md#later). In standalone mode a fleet with `spec.bridge.manage: true` sends the rendered
  configuration under the key `myriarch.yaml`, so the Bridge configuration has to name a config entry with that key. The
  server enforces this in the reconcile step ([OpAMP server](opamp-server.md#bridge-agents)).

### Comparison in short

Option a gives one agent per pod with full capabilities (component health, inventory, rollback, validation) and a small
blast radius, since a remote config changes only the collector configuration. Option b gives one agent per cluster, pod
phase health only, and lets the server change the whole pod specification. Deployments with many nodes per cluster
produce tens of agents under option a, which is well within the design range of one to five thousand agents.

## Collector configuration merge

The collector's configuration library merges maps recursively and replaces every other value, including lists and
`null`, with the later one ([confmap](https://github.com/open-telemetry/opentelemetry-collector/tree/main/confmap)). An
alpha feature gate, `confmap.enableMergeAppendOption`, appends lists for `service::extensions`, `service::**::receivers`
and `service::**::exporters`; it is documented as not intended to be stabilized as it is. Keys are interpreted as paths
with `::`, so keys that contain `::` are ambiguous. The supervisor adds two special cases when it merges: it joins and
de-duplicates `service::extensions`, and it merges `service::telemetry::resource::attributes` by name. Components were
renamed to snake case (for example `host_metrics`, `file_log`, `otlp_grpc`); old names remain as deprecated aliases that
log a warning. `otelcol-contrib components` lists only the new names while the OpAMP extension reports both. `otelcol-contrib
validate` builds the pipelines and therefore fails for components that exist only on another operating system.

## OpAMP library behaviour

Source: [opamp-go v0.25.0](https://github.com/open-telemetry/opamp-go/tree/v0.25.0) and the
[OpAMP specification](https://github.com/open-telemetry/opamp-spec/blob/main/specification.md).

Server side:

- The server library can run its own HTTP server or be attached to an existing one. Attaching returns a handler and a
  connection-context hook; the hook must be set on the HTTP server, or the plain HTTP transport fails.
- The connecting callback runs for every WebSocket handshake and every HTTP poll; a rejection carries a status code and
  headers, and clients honour `Retry-After` on 429 and 503.
- For WebSocket the context of the connected callback is already cancelled, and the message callback gets a background
  context. The send call ignores its context and a write deadline on the socket does not help because the WebSocket
  library resets it per frame. A plain HTTP connection can only answer the request it is handling and cannot push.
- There is no server-side WebSocket ping; liveness depends on agent heartbeats (30 seconds by default).
- The maximum message size defaults to 64 MiB.

Client side:

- The capabilities, the agent description, the initial health (when health is reported) and the available components
  (when they are reported) must be set before start. Package support requires a state provider together with both package
  capabilities.
- The first message holds the full state (with the components as a hash only). The WebSocket client sends the full
  state only for its first connection; after a reconnect the next message can be almost empty, so a server must ask for
  the full state.
- A restart command is honoured only with the matching capability, and a message containing a command ignores all its
  other fields.
- In this version, setting a TLS configuration forces the secure scheme, even for a `ws://` URL; clients for plain
  endpoints must not set it.
- Package sync: the offered set is complete, local packages that are not offered are deleted, a status goes through
  installing and downloading to installed or failed, and the install callback runs synchronously and is responsible for
  verifying the hash. Installed is reported as soon as that callback returns.
- Protocol details (messages, flags, capability bits, status values) are defined by the
  [protobuf file](https://github.com/open-telemetry/opamp-spec/blob/main/proto/opamp.proto) of the specification.
  Downloadable files can carry headers, which lets a server hand out a short-lived download token.

## Verifying Sigstore bundles in Go

Source: [sigstore-go v1.3.0](https://github.com/sigstore/sigstore-go/tree/v1.3.0) and its
[verification guide](https://github.com/sigstore/sigstore-go/blob/v1.3.0/docs/verification.md). The library is stable
for production use, but without key management service support and without container image verification.

How myriarchd and the updater use it, in prose:

- Load the trusted root from a file or from the Sigstore TUF repository, create a verifier that requires at least one
  signed certificate timestamp, one transparency log entry and one observer timestamp, load the bundle from JSON, and
  verify it against a policy made of the artifact digest and a certificate identity (issuer plus a subject pattern).
- Verifying with the digest means the archive does not need to be read again. The digest comes from the `.sha256` file, and
  the host computes the digest of what it actually downloaded.
- Pattern matching is not anchored unless the pattern is; write patterns with `^` and `$`.
- Certificate extensions such as source repository and ref can be pinned in addition to the subject.
- Detached signature and certificate pairs are not a supported input; building a bundle from them needs a transparency
  log entry looked up online, so only bundles are accepted.

Trusted root, air-gapped use ([options in the TUF package](https://github.com/sigstore/sigstore-go/blob/v1.3.0/pkg/tuf/options.go)):

- By default the library uses an embedded TUF root, the public repository at `tuf-repo-cdn.sigstore.dev` and a cache
  under the user's home directory. A service account often has no usable home, so a cache path must be set.
- The library itself recommends providing the trust root file directly for air-gapped environments instead of tuning TUF.
  A `trusted_root.json` was observed to hold two Rekor logs, two certificate transparency logs, two Fulcio CA entries and
  a timestamp authority, about 6 KB. It must be refreshed after a key rotation, which is why an air-gapped setup needs a
  process that exports it on a connected host and imports it. A TUF mirror is possible as well.
- Observed results with real 0.162.0 assets: online and offline verification both pass; a wrong workflow, a wrong tag, a
  wrong version or a wrong digest all fail; TUF mode without network and cache fails with a TUF refresh error.

## Release tracking and rate limits

Releases are read through the [GitHub REST API](https://docs.github.com/en/rest/releases/releases) with conditional
requests ([ETags](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api#use-conditional-requests-if-appropriate)).
Unauthenticated requests are limited to 60 per hour and a 304 answer still counts, see the
[rate limit documentation](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api). Release
changelogs are in the `CHANGELOG.md` files of the [core](https://github.com/open-telemetry/opentelemetry-collector/blob/main/CHANGELOG.md)
and [contrib](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/main/CHANGELOG.md) repositories.
Since 0.162.0 the contrib changelog uses combined headings such as `## v1.1.0/v0.162.0`.

## PostgreSQL facts

- `LISTEN`/`NOTIFY`: a payload is at most 8,000 bytes; a notification sent in a transaction is delivered at commit;
  delivery is best effort; the listener needs its own connection ([documentation](https://www.postgresql.org/docs/current/sql-notify.html)).
- Session level advisory locks (`pg_try_advisory_lock`) are released when the session ends
  ([documentation](https://www.postgresql.org/docs/current/functions-admin.html#FUNCTIONS-ADVISORY-LOCKS)). A connection pooler
  in transaction mode breaks both mechanisms.
- Embedded PostgreSQL for development and tests ([embedded-postgres](https://github.com/fergusstrange/embedded-postgres)):
  the default port 5432 collides when test packages run in parallel; starting the server clears its runtime path, which
  by default contains the downloaded binaries; extraction can race between processes; servers can be orphaned after a
  panic or timeout; locale and time zone are inherited from the shell; the server does not run as root. A cold start
  needs about ten seconds (download and unpack), a warm start under a second.

## Upstream status (as of 2026-12-09)

The issue rows were checked on 2026-10-08 through the public GitHub issue pages and API and not again since. The rows on the
review of 0.163.x to 0.166.0, on v0.163.0, on supervisor 0.166.0 and on `reports_remote_config` are from 2026-12-09, the row on the tested
version from 2026-12-10. The other
release rows and the source review of the supervisor and of the OpAMP Bridge are from 2026-10-15 (tags listed with `git ls-remote`, sources read
in shallow clones).

| Item | Status |
|---|---|
| [opentelemetry-collector-contrib #33947](https://github.com/open-telemetry/opentelemetry-collector-contrib/issues/33947), "Implement collector executable updates" | Closed on 2025-04-04 as not planned. The supervisor README still links it in the feature table for "Updates the Collector binary". |
| [opentelemetry-collector-contrib #47272](https://github.com/open-telemetry/opentelemetry-collector-contrib/issues/47272), "Implement Package Upgrades in the Supervisor" | Open, last updated 2026-09-01. It is a staged plan of seven changes: capabilities and docs, configuration surface and verification interfaces, Cosign verification, tar.gz extraction, package manager, binary update with rollback, end-to-end tests. |
| [#50685](https://github.com/open-telemetry/opentelemetry-collector-contrib/issues/50685), "Package Upgrades - Cosign verifier" | Open, last updated 2026-09-05. A verifier for Cosign keyless signing, the mechanism of the official releases, is in progress. |
| [#47298](https://github.com/open-telemetry/opentelemetry-collector-contrib/issues/47298) (initial skeleton), [#48791](https://github.com/open-telemetry/opentelemetry-collector-contrib/issues/48791) (configuration and interfaces), [#49766](https://github.com/open-telemetry/opentelemetry-collector-contrib/issues/49766) (tar.gz extractor) | Closed as completed. |
| Contrib release on 2026-10-15 | The tags `v0.163.0` and `cmd/opampsupervisor/v0.163.0` exist (commit of 2026-10-14 UTC). The project was then built and tested against [v0.162.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.162.0), published 2026-09-29. |
| Review of 0.163.x to 0.166.0 (2026-12-09) | Read: the release notes and changelogs of contrib, core and the releases repository, and the sources of `cmd/opampsupervisor`. The rendered supervisor keys, the command lines (`--config`, `--version`, `validate --config`), the storage files, the health endpoints, the asset names and the archive layout of Myriarch were compared with them, and the 0.166.0 `linux_amd64` archive and the supervisor binary were verified with the pinned cosign against the identities of Myriarch. No change breaks v0.4.0. Run: the end-to-end test passed with otelcol-contrib and opampsupervisor 0.166.0 on darwin/arm64 (`E2E_REAL=1 E2E_REAL_VERSION=0.166.0 scripts/e2e.sh` on 2026-12-09: both binaries matched their published `.sha256`, the remote configuration was applied, and the collector reported version 0.166.0 and was healthy). Not run: Linux and Windows hosts, the Kubernetes images and the pair of a 0.162.0 supervisor with a newer collector were checked only by keys and sources. At the date of this review the project was still built and tested against 0.162.0 (see the next row). Two points are behaviour, not breaks; both follow. |
| Collector and supervisor 0.166.0 as the tested version (v0.5.0, 2026-12-10) | The pins of `ci/versions.env`, the chart `myriarch-collector`, the default of `install-linux.sh` and the test environments move from 0.162.0 to 0.166.0; the update tests run from 0.165.0 to 0.166.0. The release tracker fixtures hold v0.165.0 and v0.166.0, the component list of 0.166.0 comes from a real collector (current names and the deprecated aliases that the opamp extension reports), and the alias table has 69 entries (13 more than for 0.162.0). The templates and the keys of the supervisor are unchanged. |
| Release v0.163.0 of the releases repository | It has no `otelcol-contrib` archives (16 assets, all for the eBPF profiler). v0.163.1 followed on the same day with the full set; v0.163.2 (2026-10-21) is a rebuild with a newer Go and CA bundle. The supervisor tags `cmd/opampsupervisor/v0.163.0` to `v0.163.2` are complete. The release tracker lists 0.163.0, but a download of it fails with HTTP 404 (never a wrong binary): do not select or allow 0.163.0, use 0.163.1 or later. |
| Supervisor 0.166.0: restart during an apply | Reported as `FAILED` with the original hash (#52300); handled from v0.5.0 ([one retry per agent and hash](opamp-server.md#supervisor-restart-during-an-apply)); see [Restart while a remote config is applying](#restart-while-a-remote-config-is-applying). Up to 0.163.0 the stored `APPLYING` stayed: the code of v0.162.0, v0.163.0 and main (2026-10-15) is the same in every function that matters. |
| `reports_remote_config` | From 0.163.0 the supervisor refuses to start when it is `true`; 0.166.0 removes it, and a configuration that sets it no longer loads ([#49763](https://github.com/open-telemetry/opentelemetry-collector-contrib/pull/49763)). Myriarch never renders it. |
| OpenTelemetry Operator | The tag `v0.161.0` exists (commit of 2026-10-13); the notes name 0.160.0 as the reviewed version. The Bridge sources of v0.160.0, v0.161.0 and main (2026-10-14) were compared; the identifying facts are the same, see [OpAMP Bridge: identity, modes and remote config](#opamp-bridge-identity-modes-and-remote-config). To confirm again at the Operator release tag that is current when Bridge support is documented. |
| OpAMP Bridge: standalone mode and mode attribute | Standalone mode first shipped in 0.154.0 ([#4986](https://github.com/open-telemetry/opentelemetry-operator/pull/4986)), the attribute `opentelemetry.io/opamp.bridge.mode` in 0.157.0 ([#5424](https://github.com/open-telemetry/opentelemetry-operator/pull/5424)). |

Consequence for the design: the supervisor still has no working binary update path, so `myriarch-updater` remains
necessary. Once upstream finishes the work, a supervisor-native executor could reuse the same package offers, because
the offers already follow the draft.
