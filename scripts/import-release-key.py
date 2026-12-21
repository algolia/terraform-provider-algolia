"""Prepare an isolated signing keyring for the GoReleaser step."""

import base64
import os
from pathlib import Path
import subprocess
import tempfile


key = os.environ.pop("GPG_PRIVATE_KEY").encode()
passphrase = os.environ.pop("PASSPHRASE").strip().encode()
if b"-----BEGIN PGP PRIVATE KEY BLOCK-----" not in key:
    key = base64.b64decode(key)

home = Path(tempfile.mkdtemp(prefix="gnupg.", dir=os.environ["RUNNER_TEMP"]))
os.environ["GNUPGHOME"] = str(home)
with open(os.environ["GITHUB_ENV"], "a") as env:
    print(f"GNUPGHOME={home}", file=env)

# Cache the passphrase for the 30-minute release job. A test signature
# unlocks the key so GoReleaser never needs the passphrase.
(home / "gpg-agent.conf").write_text("default-cache-ttl 1800\n")
subprocess.run(["gpg", "--batch", "--import"], input=key, check=True)
subprocess.run(
    [
        "gpg", "--batch", "--yes", "--pinentry-mode", "loopback",
        "--passphrase-fd", "0", "--output", os.devnull, "--detach-sign", os.devnull,
    ],
    input=passphrase + b"\n",
    check=True,
)
