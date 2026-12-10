---
title: "Security overview"
weight: 5
description: "What Myriarch protects and how: sign-in and roles, the audit log, Git as the frame, signed artifacts, outbound connections, secrets, and FIPS 140."
---

This page is the short version of the [security model](model.md). Each section names the idea and links to the details, so that
you can see where to read on. To report a vulnerability, follow [SECURITY.md](../../SECURITY.md); the supported versions are listed
there.

## Sign-in and roles

Users sign in with OpenID Connect, or with the bootstrap admin until single sign-on is set up. A role limits what a user and an API
token can do. The details are in [Sign-in](model.md#sign-in) and [Roles](model.md#roles) of the security model, and the operator
guide is [Authentication](../operations/authentication.md). The roles and their rights are listed under Roles in the security model.

## The audit log

Every state-changing action is audited: who did what, when and to which object. The log and its retention are described in
[Audit](model.md#audit).

## Git as the frame

Declarative objects (blueprints, fleets, rollout policies and the allowed collector versions) live in Git. The web UI and the REST
API choose within the frame that Git sets, for example the target version of a fleet among the allowed versions, and every such
choice is audited. See [ADR-0003](../adr/0003-gitops-as-source-of-truth.md).

## Signed artifacts and offline verification

Release files, container images and Helm charts are signed with a keyless Sigstore signature. You can verify release files
offline with a trusted root file; images and charts are verified by digest against the registry or a mirror that carries their
signatures. [Verify releases](verify-releases.md) shows how. The server verifies the collector packages before it caches and
offers them, and the host agent verifies them again before it installs them: [Artifact verification](model.md#artifact-verification) and
[Host-side checks of the updater](model.md#host-side-checks-of-the-updater).

## Outbound connections

Every outbound connection of the server (identity provider, Git, the GitHub API, the artifact and release sources, Sigstore,
executors and notifications; not the database) goes through one checked set of clients. It refuses loopback, private and
other internal addresses unless you list them as allowed (development mode turns the check off), so a target such as your Git server, mirror or identity provider is
opened explicitly. See [Outbound connections](model.md#outbound-connections).

## Secrets

Secrets come from files and environment variables, are never in Git, and log and error messages name a setting, never its value. See
[Secrets handling](model.md#secrets-handling).

## FIPS 140

There is no validated build of Myriarch and no tested FIPS mode.

## Where to read on

- [Security model](model.md): the trust boundaries, the controls, the settings that govern them and the remaining risks.
- [Security policy](../../SECURITY.md): how to report a vulnerability and which versions get fixes.
- [Verify releases](verify-releases.md): how to check a release before you run it.
