# Publishing a release

Start on an up-to-date `main`. Replace `x.y.z` with your version.

1. **Draft the notes (optional).** Ask your AI assistant: “Prepare release notes for vx.y.z from the changelog and merged PRs since the last release.” Review `RELEASE_NOTES.md`. Without a draft, the script uses the changelog.
2. **Run `make release VERSION=x.y.z`.** Review the diff and notes. Type `e` to edit the notes or `y` to sign, push and open the PR. Type `n` or press Enter to cancel and restore your original draft.
3. **Merge the PR**, then run `make tag VERSION=x.y.z`. It checks CI on the merged commit, then signs and pushes the tag.
4. **Publish on GitHub.** Pushing the tag starts the [Release workflow](https://github.com/algolia/terraform-provider-algolia/actions/workflows/release.yml). It builds the provider, signs the checksums, creates a draft from `RELEASE_NOTES.md` and verifies the files.

   Once **Release** passes, open [GitHub Releases](https://github.com/algolia/terraform-provider-algolia/releases), review the draft and click **Publish release**. This locks the tag and files. Check that [Verify published release](https://github.com/algolia/terraform-provider-algolia/actions/workflows/verify-assets.yml) passes.
