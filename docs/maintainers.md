# Maintainer checklist

This guide describes recommended repository settings and release steps. The supplied workflows read the checkout and run tests. They do not publish packages, create tags, deploy the demo or change repository settings.

## After the first push

1. Confirm the default branch is `main`. Use the description “Experimental programming language for LLMs, with a ticket tracker and reproducible comparisons against Python and TypeScript.” Suggested topics include `programming-language`, `llm`, `interpreter`, `webassembly`, `sqlite` and `benchmark`.
2. Verify the license, screenshot, four research links and citation metadata on the repository home page. Confirm the [code owner](../.github/CODEOWNERS) has write access. Update that file if ownership changes.
3. Enable Issues and GitHub Actions if needed. Check the issue forms, pull request template and [security policy](../SECURITY.md). Enable private vulnerability reporting or provide a working private channel before inviting reports. See [GitHub's private reporting guide](https://docs.github.com/en/code-security/how-tos/report-and-fix-vulnerabilities/report-privately).
4. Review the [CI run](https://github.com/leandro-jm/ai-lang/actions/workflows/ci.yml). Run the [reference audit](https://github.com/leandro-jm/ai-lang/actions/workflows/reference.yml) manually on the imported commit. The reference workflow also runs for version tags and pull requests that change the recorded data or workflow.
5. After a successful CI run, consider a ruleset for `main` that blocks force pushes and deletion and requires the **Language, API and browser** check. Keep the conditional reference audit optional for ordinary pull requests. Match required reviewer counts to the number of available maintainers.
6. Review Dependabot alerts and update requests. Check tokenizer changes separately because they can change the reported counts. Confirm upstream notices before distributing built artifacts.

## Review a contribution

Use a fresh checkout and review changes to workflow permissions, install scripts, the SQL catalog, session handling and database writes. Run only trusted code on a development machine. Review failing checks and reproduce the reported behavior before merging.

The [CI configuration](../.github/workflows/ci.yml) uses a read-only token and actions pinned to commits. Review updates to those pins against upstream releases. Keep writable credentials out of pull request jobs.

## Prepare a version

1. Decide whether the release changes the measured application. Choose a version and keep the changelog, OpenAPI version, npm package manifests and lockfiles, CLI documentation and citation metadata consistent. Record breaking language and HTTP changes.
2. From a clean checkout run `make ci`, [browser tests](../CONTRIBUTING.md#browser-tests) and `make audit` for a release retaining the exact measured sources. A changed application requires either a refreshed experiment or an explicit reference to the earlier version and its dataset.
3. To refresh the study, use `make reproduce OUT=artifacts/candidate` on an otherwise idle host. Inspect raw timings, versions, file hashes and test outcomes. Keep the seven result files together. Replace the reference files only in a dedicated change, update the README, [measurement notes](measurement.md) and [PDF](Results.pdf), then run `make audit` again. Record the old commit for comparison.
4. Inspect `git status --short` and `git diff --check`. Review license notices and verify that no local database, access token, environment file, binary or private URL is staged.
5. Once approved, move the preview notes from Unreleased to a dated entry. Tag the reviewed commit with an annotated version such as `v0.4.0`. Check both workflows on the tag before creating a public release. Include the commit, prerequisites, limitations, report link and any compatibility notes. Never reuse an existing tag for a different commit.

For an experimental release, state which outcomes are measured and which are estimates. A change to benchmark scope belongs in the release notes even when the program's behavior is unchanged.
