---
title: Release Management
type: subject
status: implemented
tags: [engineering, releases, deployment]
---

# Release Management

## Purpose

Publish identifiable installation versions independently from ongoing development. [Production deployment](production-deployment.md) owns installation, updates, persistent data and recovery; public repository visibility remains a separate owner decision.

## Versions and source

[VERSION](../../VERSION) is the application release version; the frontend package version tracks it. OpenAPI has its own contract version and does not need the same number. Development continues on `main`. Annotated version tags identify immutable release commits. Use an isolated release branch when ongoing development must be excluded from the selected snapshot.

Version `0.2.0` is the feature increment after `0.1.1`. Use a new patch version for compatible corrections. During `0.x`, explain any incompatible configuration/data/API change explicitly. A release candidate can use `0.1.0-rc.1` when server validation is not complete. Never move a published version tag or replace its image archive with different content; publish a new version for corrections.

## Release contents

The repository is public. Release packaging remains manual and requires no registry or unattended server updates. [The changelog](../../CHANGELOG.md) records features, known limits and upgrade implications.

Each GitHub Release includes the following files.

- `roostmail-0.2.0-source.tar.gz` contains clean versioned source, Dockerfiles, Compose and operator instructions.
- `roostmail-0.2.0-linux-amd64-images.tar.gz` contains the tagged `roostmail/backend:0.2.0` and `roostmail/frontend:0.2.0` images from that source.
- `SHA256SUMS` lists the hashes of both archives. Dependency containers retain their pinned Compose digests and are pulled separately.

Image archives support the initial Linux amd64 server. Runtime images declare source, application version and Apache 2.0 metadata. Other architectures and automated registry publication are not part of this release.

## Publication procedure

1. Finish the scoped implementation, tests and documentation. Synchronize VERSION/package version/changelog and inspect the staged inventory for private configuration, credentials and generated captures.
2. Build both Dockerfiles with the intended version. Run fresh production startup, application checks, migration reapplication, process restart and coordinated backup/restore in isolated volumes. Record actual outcomes and pending provider checks.
3. Commit the completed change. Create an annotated tag for that exact commit; produce source with `git archive`, never a directory archive of a working checkout containing ignored configuration.
4. Export both versioned application images with `docker save` and gzip. Compute SHA-256 checksums. Keep generated assets in ignored `.cache/` or outside the checkout. Verify source application files match the validated build input.
5. Push the commit/tag, create a draft GitHub Release, attach all three assets and release notes, then publish. GitHub's automatic source downloads are also available but do not contain application images.
6. Install that explicit version and retain its environment, keys and data volumes. Check readiness and real login before making it available to users. A GitHub Release does not deploy another installation automatically.

For subsequent releases, back up the existing installation first. Load/build the new explicit images, select the matching versioned source/configuration and run the documented upgrade command. Review migrations before relying on an image rollback. Never update a live installation by following an unpinned `main` checkout or a mutable `latest` image.

## 0.2.0 scope

Version 0.2.0 brings the [resumable receiving and search changes](../platform/mail-reliability-plan.md) and [priority Inbox checks](../platform/mail-receiving.md#priority-inbox-checks) to the 0.1.1 installation. It includes migrations 31–33 and the original operator backup correction. See [upgrade instructions](production-deployment.md#priority-receiving-upgrade) and [release verification](testing.md#020-release-verification).

The [0.2.0 GitHub Release](https://github.com/LucasJandrey5/roostmail/releases/tag/v0.2.0) was published on 2026-12-22 at `8b3d05b`. The source, image archive and checksum file matched the uploaded digests. The authorized installation now runs 0.2.0 at schema 33 with both check options enabled on both connections. [Production verification](testing.md#020-production-rollout) records backup, rollout and live observations.

## 0.1.1 scope

The owner selected the 24 completed commits through `4ebfdc8` for 0.1.1. Branch `release/0.1.1` isolates that baseline from subsequent receiving/search work on `main`. The release adds version metadata and the verified backup archive ownership correction, and contains migrations through 30. Migrations 31–32 and resumable receiving/partial-search recovery remain outside this tag for a later version. Do not tag the newer development branch as 0.1.1 or merge its work into this release.

Both application images use the validated release application input. Later operator-script and documentation commits do not change their compiled application contents. [Testing](testing.md#011-release-verification) records build, upgrade, fresh-start and restoration evidence. Production source selection must match the tag even when development continues independently.

## Verification and limits

Version 0.1.1 was deployed on the authorized existing installation after a coordinated 0.1.0 backup. Schema 30, public HTTPS login/readiness and retained canonical identities/keys were verified; the scheduled backup timer remains active. The pre-upgrade source, images and backup remain available for recovery.

The 0.1.0 release is an early self-hosted baseline, not a claim that all production/provider scenarios have been validated. [Testing](testing.md) records the executed packaging and installation checks. Hostinger complete live delivery/callback checks, off-server backup transport and installation sizing remain stated limits. Secrets, administrator identity and server-specific credentials are not release assets.

## Related notes and sources

- [Publication status](open-source.md), [production deployment](production-deployment.md), [task commits](assistant-context.md#task-commits), [roadmap](../product/roadmap.md).
- [Semantic Versioning](https://semver.org/).
- [GitHub release management](https://docs.github.com/en/repositories/releasing-projects-on-github/managing-releases-in-a-repository).
