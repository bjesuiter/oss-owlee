# Owlee fork releases

This fork publishes Linux ARM64 and AMD64 images to
`seamark.cr/codemonument.com/oss-owlee`. Keep `main` aligned with upstream.
Use `fork-main` for releases. Run tests and dependency audits locally before pushing. Branch pushes and pull requests trigger no workflows on this branch.
The workflow on this branch ignores upstream `v*` tags and contribution tags.

## Set up publishing

In GitHub, configure the `seamark` environment to allow only tags matching
`fork-v*`. Create a dedicated [ATProto app password](https://bsky.app/settings/app-passwords)
for `codemonument.com` without direct message access. Store it as the environment
secret `SEAMARK_APP_PASSWORD`. To set or rotate it, run this command and paste
the app password at the hidden prompt.

```sh
gh secret set SEAMARK_APP_PASSWORD --env seamark --repo bjesuiter/oss-owlee
```

Only the image build and manifest jobs use [Seamark Docker login](https://seamark.dev/install).
The AMD64 runner generates the SBOM from the local image after its smoke test.
The GitHub release job downloads this artifact without registry credentials.
No desktop credential helper is needed on the runners.

## Prepare a release

Use Bash 4 or newer, Git, jq, Bun and the Go version in `go.mod`.
Review the change files and regenerate third-party notices before releasing.

```sh
git switch fork-main
git pull --ff-only origin fork-main
scripts/change.sh --notes
(cd apps/web && bun install --frozen-lockfile)
scripts/third-party-licenses.sh
git diff -- THIRD_PARTY_LICENSES
```

Commit and push any updated notices first. From a clean, synchronized checkout,
run `scripts/release.sh`. The current upstream version `0.1.0` yields
`0.1.0-fork.1`, then `0.1.0-fork.2`. When integrating a newer upstream
release, keep its plain version in both version files and fetch its upstream
tag before preparing the next fork release. The counter starts again at 1.
Confirm the proposed version and review the separate push prompt. The
script updates the changelog, Go version and web package, then creates an
annotated tag such as `fork-v0.1.0-fork.1`. Confirming pushes the branch and tag
atomically. Before pushing, `scripts/undo-release.sh` restores the change files
and removes the local release commit and tag.

## What gets published

1. The workflow checks the tag against the version and release commit on the
   first-parent history of `fork-main`. It checks license notices, builds both static
   binaries and verifies their version strings.
2. Each native runner pushes a staging image under a commit and architecture
   tag and checks the exact digest against `/api/health/ready` with SQLite.
3. The workflow combines the two tested digests. For `0.1.0-fork.1`, the
   image tags are `0.1.0-fork.1`, `0.1.0-fork`, `latest` and the short commit ID.
   GitHub treats numbered fork builds as regular releases even though SemVer
   sorts them before the corresponding upstream version. GitHub stores the
   provenance attestations.
4. The GitHub release includes both binaries, an AMD64 SPDX SBOM, checksums,
   `LICENSE`, `NOTICE`, `THIRD_PARTY_LICENSES` and the changelog entry.
   The fork has no Coolify deployment or upstream CDN publishing step.

Rerun failed jobs on the same tag. Check the registry first because a failed
run can leave published images. Avoid rerunning an older release after a
newer one has published, as that can move the aliases backwards.

## Verify a release

Sign in to Seamark before pulling, even for public images. Replace the example version with the published one.

```sh
image=seamark.cr/codemonument.com/oss-owlee:0.1.0-fork.1
docker buildx imagetools inspect "$image"
docker pull --platform linux/arm64 "$image"
gh attestation verify "oci://$image" --repo bjesuiter/oss-owlee
gh attestation verify owlee-aarch64-linux --repo bjesuiter/oss-owlee
```

## Change files

Use `scripts/change.sh` for changes visible to users. See
[AGENTS.md](AGENTS.md#change-files) for types and wording.
