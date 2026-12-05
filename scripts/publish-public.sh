#!/usr/bin/env bash
# Publish a sanitized open-source snapshot of the current commit to GitHub.
#
# The public repo receives one squashed commit per run; internal history and
# the self-hosted Gitea CI machinery stay private. Run after committing:
#
#   ./scripts/publish-public.sh
#
# Override the destination with PUBLIC_REMOTE=git@github.com:you/repo.git
set -euo pipefail

PUBLIC_REMOTE="${PUBLIC_REMOTE:-git@github.com:suyuecongcong/ITAssetPro.git}"
SRC="$(cd "$(dirname "$0")/.." && pwd)"
cd "$SRC"

if [ -n "$(git status --porcelain)" ]; then
  echo "error: working tree has uncommitted changes; commit (or stash) first" >&2
  exit 1
fi

SHA="$(git rev-parse HEAD)"
SHORT="$(git rev-parse --short HEAD)"

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
TREE="$WORK/tree"
mkdir -p "$TREE"

# Export exactly the tracked files of the current commit (never .env, data/, uploads/).
git archive "$SHA" | tar -x -C "$TREE"

# Exclude internal-only CI machinery: self-hosted runner manifests, internal
# registry/API addresses and the tests that cover them.
rm -rf "$TREE/.gitea" "$TREE/.ci" "$TREE/scripts/ci" "$TREE/tests/native"
rm -f "$TREE/scripts/"ci-*.test.mjs
# Internal CI design docs describe the private runner infrastructure.
rm -f "$TREE/docs/ci-release.md" "$TREE/docs/quality-coverage.md"
rmdir "$TREE/tests" 2>/dev/null || true

# Safety net: refuse to publish if internal infrastructure references survive.
if grep -rqE '10\.10\.1\.|windows-deploy-docker|ci-windows-source-check' --exclude='publish-public.sh' "$TREE"; then
  echo "error: internal infrastructure references detected in export; aborting:" >&2
  grep -rnE '10\.10\.1\.|windows-deploy-docker|ci-windows-source-check' --exclude='publish-public.sh' "$TREE" | head -20 >&2
  exit 1
fi

PUB="$WORK/public"
if ! git clone --quiet "$PUBLIC_REMOTE" "$PUB" 2>/dev/null; then
  # First publish: the remote may not exist locally yet or be unreachable via clone of an empty repo.
  mkdir -p "$PUB"
  git -C "$PUB" init -q
  git -C "$PUB" remote add origin "$PUBLIC_REMOTE"
fi

rsync -a --delete --exclude='.git/' "$TREE/" "$PUB/"

cd "$PUB"
git add -A
if git diff --cached --quiet; then
  echo "Public repo already matches internal main @ $SHORT — nothing to publish."
  exit 0
fi

git -c user.name="${GIT_AUTHOR_NAME:-suyuecongcong}" \
    -c user.email="${GIT_AUTHOR_EMAIL:-suyuecongcong@users.noreply.github.com}" \
    commit -q -m "Open-source snapshot of ITAssetPro

Synced from internal main @ $SHORT ($(date +%Y-%m-%d)).
Excludes internal CI machinery (.gitea/, .ci/, scripts/ci/, tests/native/)."

git push origin HEAD:main
echo "Published snapshot of $SHORT to $PUBLIC_REMOTE (branch main)."
