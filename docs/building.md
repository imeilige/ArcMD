# Building and releasing ArcMD

Run these commands from the repository root. For a quick start and feature
overview, see the [README](../README.md).

## Package locally

Build a production package for the current platform with the pinned MyGo CLI:

```sh
CGO_ENABLED=0 go run github.com/egoist/mygo/cmd/mygo@v0.11.1 build
```

On Apple Silicon Macs, this writes `ArcMD.app` and
`arcmd-1.7.0-arm64.dmg` into `dist/darwin-arm64/`. The default macOS
signature is ad hoc, for local testing; distribution requires a Developer ID
and notarization. Add `-platform darwin/universal` for a package supporting
both Apple Silicon and Intel Macs. Package metadata lives in `mygo.json`;
keep its version in sync with `internal/app.Version`.

The macOS output path is fixed: keep `"out": "dist"` in `mygo.json` and do
not pass `-o` / `--o` to `mygo build`. MyGo appends `<goos>-<goarch>` itself;
an extra `-o dist/<version>` or `-o dist/<branch>` creates a second nesting
level and moves the app/DMG between builds. Archive old experiments outside
the repository instead of adding version- or branch-named folders under
`dist/`.

This personal branch uses `1.x.y` for upstream `0.x.y` (for example,
`0.6.1` upstream is `1.6.1` locally). Keep the minor and patch numbers
aligned with upstream so the base release stays obvious; local-only
changes do not advance the version on their own.

When bumping the version, also update the version badge URL and its
alt text in both `README.md` (Chinese) and `README.en.md` (English). The README's build badge links
to the workflow configuration; it does not claim a passing CI run. Download cards
link to the releases page until versioned packages are published.

## Arch Linux (x86-64)

With Go and `base-devel` installed, run these commands as a regular user:

```sh
CGO_ENABLED=0 go run github.com/egoist/mygo/cmd/mygo@v0.11.1 build -platform linux/amd64
(cd dist/linux-amd64 && makepkg --syncdeps --clean)
```

MyGo generates the `PKGBUILD` and its inputs from `mygo.json`. With the
default `makepkg` configuration, the package is written to
`dist/linux-amd64/arcmd-<version>-1-x86_64.pkg.tar.zst`.

Install the package below, replacing `<version>` with the version in the
generated filename:

```sh
sudo pacman -U 'dist/linux-amd64/arcmd-<version>-1-x86_64.pkg.tar.zst'
```

Launch ArcMD from the desktop menu or with `arcmd`. Upgrade the system
installation with `pacman -U` and the new package.

## GitHub Actions

[CI and packages](../.github/workflows/build.yml) runs on pull requests, pushes to
`main` / `master`, version tags (`v*`), and **Actions → CI and packages → Run
workflow**. It checks formatting, runs `go vet` and the full test suite on
macOS, then builds these packages with `CGO_ENABLED=0`:

| Platform | Architecture | Downloads |
| --- | --- | --- |
| macOS | Intel (`amd64`) | `.dmg` containing `ArcMD.app` |
| macOS | Apple Silicon / M series (`arm64`) | `.dmg` containing `ArcMD.app` |
| Windows | 64-bit (`amd64`) | NSIS installer `.exe` and portable `.zip` |
| Linux | x86-64 (`amd64`) | `.deb`, `.tar.gz`, and Arch Linux `.pkg.tar.zst` |
| Linux | ARM64 (`arm64`) | `.deb` and `.tar.gz` |

**Windows 32-bit is currently blocked by MyGo v0.11.1.** Its Windows backend
only implements `amd64` and `arm64`. A `windows/386` build selects an
unsupported backend and fails at startup, even though Go can compile it.
The packaging helper explicitly rejects that target until MyGo implements
it; CI does not publish an unusable 32-bit installer.

Download `packages-<platform>-<architecture>` from the run's **Artifacts**
section (retained for 14 days). Each includes SHA-256 checksums. macOS
packages use ad-hoc signing and are not notarized; Windows packages are
unsigned. Operating-system code signing and notarization require separate
certificates. ArcMD does not check for or install online updates; new
versions are installed by downloading a package from the releases page.

## Publish a release

To publish a release, first set the same version in `mygo.json` and
`internal/app/app.go`, update both README badges, and add a `## X.Y.Z`
section to `CHANGELOG.md`. The changelog supplies the release notes both
on GitHub and in the application. Commit the prepared source,
then push the matching tag:

```sh
git tag v1.7.0
git push origin v1.7.0
```

The workflow rejects mismatched tag/package/app versions. After every
package job succeeds, it verifies the downloads, creates a draft GitHub
Release, uploads the packages and `SHA256SUMS.txt`, then publishes it.
Tags such as `v0.2.0-beta.1` produce prereleases. A retry can finish a draft
but cannot replace an already published release. Only the release job has
write permission, using GitHub's built-in `GITHUB_TOKEN`.

For a validation run without publishing, push a preparation branch and use
**Run workflow** with that branch selected. Manual runs build all five
targets and upload Actions artifacts, including the Arch Linux package in the
`linux-amd64` artifact, but never create a Release. Do not push a version tag
until publication is intended.

To reproduce a CI build locally (Go required):

```sh
go run ./tools/ci build darwin/arm64
go run ./tools/ci build linux/amd64
```

The Linux helper generates the `PKGBUILD` and collects the Debian package and
tarball. To produce the Arch `.pkg.tar.zst` locally, run the `makepkg` step in
[Arch Linux (x86-64)](#arch-linux-x86-64). GitHub Actions runs that step in an
Arch Linux container.

Collected downloads are in `dist/release/`. Build macOS DMGs on macOS;
build Windows installers on Windows, where MyGo downloads NSIS if needed,
or install NSIS (`makensis`) on the cross-compilation host. The helper
fails when an expected installer is missing.
