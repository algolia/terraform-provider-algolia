"""Check the release commit's Tests run."""

import json
import os
import subprocess
import time


# These are the required job names from .github/workflows/test.yml.
REQUIRED_JOBS = ("Build", "Lint", "Unit Tests", "Acceptance Tests", "E2E Tests")


def api(path, items, *flags):
    cmd = ["gh", "api", f"repos/{os.environ['GH_REPO']}/actions/{path}",
           *flags, "--jq", f".{items}[] | @json"]
    try:
        return [json.loads(line) for line in subprocess.check_output(cmd).splitlines()]
    except subprocess.CalledProcessError as error:
        raise SystemExit(f"GitHub CLI failed with exit code {error.returncode}. See its error above.") from None
    except json.JSONDecodeError:
        raise SystemExit("GitHub CLI returned invalid JSON.") from None


def verify_jobs(run):
    path = f"runs/{run['id']}"
    remaining = set(REQUIRED_JOBS)
    # A partial rerun keeps successful jobs from earlier attempts.
    for attempt in range(run["run_attempt"], 0, -1):
        jobs = api(f"{path}/attempts/{attempt}/jobs", "jobs", "--paginate")
        for name in sorted(remaining):
            results = [job["conclusion"] for job in jobs if job["name"] == name]
            if not results:
                continue
            if results != ["success"]:
                raise SystemExit(f"Expected one successful {name} job, got {results}: {run['html_url']}")
            remaining.remove(name)
        if not remaining:
            return
    raise SystemExit(f"Missing required jobs: {', '.join(sorted(remaining))}: {run['html_url']}")


def main():
    sha = os.environ["SHA"]
    deadline = time.monotonic() + 45 * 60
    while True:
        runs = api(
            f"workflows/test.yml/runs?branch=main&event=push&head_sha={sha}&per_page=1",
            "workflow_runs",
        )
        status = runs[0]["status"] if runs else "not listed yet"
        if status == "completed":
            run = runs[0]
            if run["conclusion"] != "success":
                raise SystemExit(f"Tests for {sha} concluded '{run['conclusion']}': {run['html_url']}")
            verify_jobs(run)
            print(f"All required Tests jobs passed for {sha}.")
            return
        if time.monotonic() >= deadline:
            raise SystemExit(f"Timed out waiting for Tests on {sha}: {status}")
        print(f"Tests for {sha}: {status}. Waiting 30 seconds.", flush=True)
        time.sleep(30)


if __name__ == "__main__":
    try:
        main()
    except SystemExit as error:
        print(f"::error::{error}")
        raise SystemExit(1) from None
