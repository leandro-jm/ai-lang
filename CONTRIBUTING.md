# Contributing to AILang

Start with a small, observable change. A new boundary test, clearer diagnostic, corrected example or independent reproduction of a result is useful. Read the [code of conduct](CODE_OF_CONDUCT.md). Report sensitive issues through [the security policy](SECURITY.md).

## Choose a task

- For a bug, include the smallest failing program or HTTP request, expected behavior and exact version.
- For a new primitive, show how an existing program would change. Specify input types, failure behavior and resource limits. For a larger change, open a [proposal](https://github.com/leandro-jm/ai-lang/issues/new?template=proposal.yml) to discuss trade-offs.
- For research, start with the [roadmap](ROADMAP.md) and [measurement guide](docs/measurement.md). A result that challenges the current conclusions is welcome.

## Local development

Fork the repository, clone your fork and create a branch from an up-to-date `main`. Run commands from the repository root. A standalone CLI change needs only Go and Make. For the complete test suite use Linux, GNU Make, Go 1.25, a C compiler, system SQLite, Python 3.12, Node.js 24 and npm. The [local setup guide](docs/local.md) covers the three servers.

```sh
git switch -c fix/triage-boundary
make cli
./bin/ail focus ailang/examples/triage/queue.ail urgent
make help
```

All core tests run locally. The npm commands fetch pinned tools. The project uses no model API key. Use fictional data only.

| Change | Checks to run |
| --- | --- |
| Language, CLI or Go host | `make test race` for Go, CLI and HTTP checks, or `(cd ailang && go test ./engine)` for the engine alone |
| API, schema or role permissions | `make test check docs` and update the shared OpenAPI contract |
| UI or browser bridge | `make browser` after the setup below |
| Documentation | `make docs` and run any example you changed |
| Benchmark or tokenizer | `make smoke` for fresh data and verifier tests. For the recorded release, run `make audit`. |
| Full local CI | `make ci` and the browser checks below |

## Browser tests

The first run downloads Chromium. On Linux, append `-- --with-deps` to the second command if system browser libraries are missing. That option may need administrator privileges.

```sh
make browser-deps
npm run --prefix tests/browser install:chromium
make browser
```

To reuse an existing Chromium installation, run `CHROMIUM_PATH=/path/to/chromium make browser`. The tests open the native and WebAssembly apps at widths of 390 and 1,200 pixels. Each case uses temporary local state.

## Coding and test conventions

1. Keep identifiers, comments, messages and documentation in English. Use `gofmt` on Go code. Match nearby style elsewhere. Write one AILang function per line.
2. Add a failing example for a bug, then fix it. Include boundary cases and test the observable behavior. Use [the architecture map](docs/architecture.md) to find the right layer.
3. Keep the three HTTP implementations consistent. For a new operation, update the route manifest, both baselines, OpenAPI, authorization checks and HTTP tests together. Use bound parameters for database values.
4. Commit lockfile updates with dependency changes. Exclude installed packages, generated binaries, local databases, browser state and secrets.
5. Preserve the published files under `results/` during routine changes. A different hash is expected after editing measured files. Run `make reproduce OUT=artifacts/my-run` for your own data and report the exact commit. Describe any intentional replacement of the reference dataset separately.

## Submit a pull request

Keep each change focused. Run `git diff --check`, review staged files and write a short commit message describing the behavior change. Explain the motivation, tests run, known limitations and any change to compatibility. Include a screenshot for a visible UI change. You can use an AI assistant, but you are responsible for checking the code, tests and rights to the contribution.

The maintainer reviews changes for correctness, scope and reproducibility. Expect questions when an optimization shifts work from the application into a built-in or host. Contributions are made under the [project license](LICENSE). Include attribution and terms for third-party material.
