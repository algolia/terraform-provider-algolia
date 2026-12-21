#!/usr/bin/env bash
set -euo pipefail

# Pass secrets through stdin only, never through child environments.
export -n GPG_PRIVATE_KEY PASSPHRASE
GNUPGHOME=$(mktemp -d "$RUNNER_TEMP/gnupg.XXXXXXXX")
export GNUPGHOME
echo "GNUPGHOME=$GNUPGHOME" >> "$GITHUB_ENV"
echo 'default-cache-ttl 1800' > "$GNUPGHOME/gpg-agent.conf"

if [[ $GPG_PRIVATE_KEY == *"-----BEGIN PGP PRIVATE KEY BLOCK-----"* ]]; then
  printf '%s\n' "$GPG_PRIVATE_KEY"
else
  base64 --decode <<< "$GPG_PRIVATE_KEY"
fi | gpg --batch --import

# Match the old action's whitespace trimming and unlock the key for GoReleaser.
shopt -s extglob
PASSPHRASE=${PASSPHRASE##+([[:space:]])}
PASSPHRASE=${PASSPHRASE%%+([[:space:]])}
gpg --batch --yes --pinentry-mode loopback --passphrase-fd 0 \
  --output /dev/null --detach-sign /dev/null <<< "$PASSPHRASE"
