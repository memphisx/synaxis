#!/usr/bin/env bash
# Keep public aliases on their previous build if release creation fails.
set -euo pipefail
: "${GITHUB_REPOSITORY:?}" "${GITHUB_SHA:?}" "${GITHUB_REF:?}" "${DIGEST:?}"
[[ $DIGEST =~ ^sha256:[0-9a-f]{64}$ ]] || exit 1
image="ghcr.io/$(printf '%s' "$GITHUB_REPOSITORY" | tr '[:upper:]' '[:lower:]')"
current_main() {
  local head
  head=$(gh api "repos/$GITHUB_REPOSITORY/git/ref/heads/main" --jq .object.sha)
  [[ $head =~ ^[0-9a-f]{40}$ ]] || exit 1
  if [[ $head != "$GITHUB_SHA" ]]; then
    echo "Main has advanced. Leaving release creation and latest to the newer build."
    exit 0
  fi
}
promote() {
  docker buildx imagetools create --tag "$image:$1" "$image@$DIGEST"
}
case "$GITHUB_REF" in
  refs/heads/main)
    current_main
    if [[ -n ${TAG:-} ]]; then
      gh release create "$TAG" release/*.tar.gz release/synaxis-android.apk release/SHA256SUMS \
        release/SYNAXIS-SHA256 release/SYNAXIS-SHA256.sig \
        --target "$GITHUB_SHA" --title "$TAG" --generate-notes
      promote "$TAG"
    else
      # Recover a failed promotion when rerunning a release job. The
      # existing stable tag must belong to this commit and have a release.
      tag=$(git tag --points-at HEAD --list 'v*' --sort=-version:refname | sed -n '1p')
      if [[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
        test "$(gh release view "$tag" --json isDraft --jq .isDraft)" = false
        promote "$tag"
      fi
    fi
    current_main
    promote latest
    ;;
  refs/tags/v*)
    promote "${GITHUB_REF#refs/tags/}"
    ;;
  *) exit 1 ;;
esac
