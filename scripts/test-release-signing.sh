#!/usr/bin/env bash
set -euo pipefail

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

export GNUPGHOME="$tmp"
gpg --batch --pinentry-mode loopback --passphrase test \
  --quick-generate-key 'Release test <release@example.org>' ed25519 sign 1d
key=$(gpg --batch --pinentry-mode loopback --passphrase test --armor --export-secret-keys)

RUNNER_TEMP="$tmp" GITHUB_ENV="$tmp/env" GPG_PRIVATE_KEY="$key" PASSPHRASE=test \
  bash scripts/import-release-key.sh

# Use GoReleaser's signing arguments with only the keyring from the import step.
sha256sum .goreleaser.yml > "$tmp/SHA256SUMS"
GNUPGHOME="$(sed -n 's/^GNUPGHOME=//p' "$tmp/env")" \
  gpg --batch --output "$tmp/signature" --detach-sign "$tmp/SHA256SUMS"
gpg --batch --verify "$tmp/signature" "$tmp/SHA256SUMS"
