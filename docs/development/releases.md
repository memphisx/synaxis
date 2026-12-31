[Manual](../README.md#development) / Development

# Publish releases

Understand the release workflow, version selection and APK signing requirements.

[Publish to GitHub Container Registry](#publish-to-github-container-registry) · [Automatic releases](#automatic-releases) · [Sign Android builds](#sign-android-builds)

## Publish to GitHub Container Registry

The GitHub-hosted Intel Mac tests the Intel client, cross-compiles the Apple Silicon client with the macOS SDK and verifies both archived binaries with `lipo`. [Native Apple Silicon tests](../../.github/workflows/apple-silicon.yml) run independently on `macos-latest` after pushes to main or manual dispatch. Publication proceeds independently of that test result.

[The workflow](../../.github/workflows/control-plane.yml) runs Go and Compose checks on pull requests. On pushes to main, version tags matching `v*`, or manual runs on those refs, it also builds a local image, smoke-tests it with Compose and publishes Linux AMD64 and ARM64 images to `ghcr.io/<owner>/<repository>`.

- Main publishes `latest`. Version tags publish their exact name, for example `v0.1.0`. Both publish `sha-<full-commit-id>`.
- Allow GitHub Actions to write packages in the destination repository. For an existing GHCR package, grant that repository workflow access to it.
- Give the repository's Actions token read access to the Etesian packages, or set the Actions secret `ETESIAN_PACKAGES_TOKEN` to a token with package read access. GHCR publishing uses the workflow's own GITHUB_TOKEN.
- Push the project including the workflow to main to trigger the first build. Check the Actions run and the repository's Packages listing before pulling.

## Automatic releases

Use Conventional Commits for changes landing on main, including squash merge titles. The first release is v0.1.0. After that, the highest applicable change since the highest reachable stable version tag determines the release.

| Example | Version change |
| --- | --- |
| `fix(api): handle disconnected clients` or `perf: reduce polling` | Patch |
| `feat(console): show session alerts` | Minor |
| `feat(client)!: change the wire protocol` or a `BREAKING CHANGE: ...` footer on a conventional commit | Major |
| `docs:`, `test:`, `ci:`, `build:`, `chore:` or `refactor:` without a breaking change | None |

The main workflow stages the image under its commit SHA. If main advances during testing, the newer build handles the release. For a version bump, the workflow creates the GitHub release with its verified downloads before promoting the staged digest to the version tag and latest. If promotion fails after release creation, rerun the publish job while that commit is still current. Allow Actions to write repository contents for tags and releases. Merge commits are skipped. Preview the next tag with `python3 .github/scripts/version.py` in a full checkout. Empty output means no release.

## Sign Android builds

The automatic release workflow builds a universal APK with the release version. Releases require both GitHub Actions repository secrets `ANDROID_KEYSTORE_BASE64` (single-line Base64 PKCS12 keystore with alias `synaxis`) and `ANDROID_KEYSTORE_PASSWORD` (same password for store and key). Missing or invalid credentials stop publication. CI checks the APK signer against the supplied certificate and the public v0.11.0 signer fingerprint in `android/release-cert.sha256`. Independent forks publishing their own app must set their own fingerprint. Keep a private backup and reuse the same key for every release.

For a local build, set `ANDROID_HOME` to an Android SDK containing `platforms;android-36` and `build-tools;36.0.0`. With a JDK, zip, unzip and OpenSSL on PATH, run `scripts/package-android.sh --check-only` to validate packaging without credentials or exporting an APK. For a signed build, provide both environment variables above and run `scripts/package-android.sh v0.7.0`. The script checks the package, version, launcher, alignment and signature and writes `.cache/release/synaxis-android.apk`.
