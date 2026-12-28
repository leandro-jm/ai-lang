# AILang

**An experimental programming language for code written by language models.**

How much code does a model need to write to build a working app? AILang 0.4 explores that question with short expressions, a small set of database operations and an editor that can replace one function after checking examples.

[First program](docs/tutorial.md) · [Language reference](docs/core.md) · [Architecture](docs/architecture.md) · [Benchmark report](docs/Results.pdf) · [Contribute](CONTRIBUTING.md) · [MIT license](LICENSE)

## Try the language

With Go 1.23 or newer and GNU Make, run these commands from a terminal. The standalone CLI needs no database, model or API key.

```sh
git clone https://github.com/leandro-jm/ai-lang.git
cd ai-lang
make cli
./bin/ail run ailang/examples/triage/queue.ail ailang/examples/triage/input.json
```

The [triage program](ailang/examples/triage/queue.ail) filters out closed tickets and flags critical tickets or tickets waiting at least an hour.

```text
urgent(x)=x.critical||x.minutes>=60
main(d)=map(filter(d.items,x,!x.closed),x,{id:x.id,site:x.site,minutes:x.minutes,level:if(urgent(x),"Urgent","Routine")})
```

The sample returns four tickets. Tickets 2 and 3 are urgent. Try `./bin/ail focus ailang/examples/triage/queue.ail urgent` to inspect the rule and its caller. The [step-by-step tutorial](docs/tutorial.md) changes that threshold and checks the boundary conditions.

## Run OnCall

OnCall is a working maintenance tracker with a web UI, eight HTTP operations, two roles and an SQLite history for every ticket. The [AILang program](ailang/oncall.ail) defines the screen, routes and business rules. A Go interpreter and host execute them. Independent [Python](python) and [TypeScript](typescript) implementations share the same web files, schema and queries.

For the native app, use Go 1.25, GNU Make, a C compiler and system SQLite. We tested the full project on Linux x86-64. From the repository root, run the following command.

```sh
make run
```

Open [127.0.0.1:8080](http://127.0.0.1:8080). Choose **Administrator**, create a ticket and mark it as **Done**. Switch to **Viewer** to inspect the history. Use fictional data. The [local setup guide](docs/local.md) covers passwords, ports, separate database files and the WebAssembly demo.

![OnCall showing eight maintenance tickets with status, priority, assignment and urgency](docs/images/oncall.png)

## What we measured

| Metric | AILang | Python | TypeScript |
| --- | ---: | ---: | ---: |
| Rules, routes and fields (tokens) | **705** | 1,162 | 1,228 |
| Same files after compaction (tokens) | **705** | 1,012 | 992 |
| App including shared UI and SQL (tokens) | **17,758** | 18,215 | 18,281 |
| Estimated cost for that output (USD) | **$0.07991** | $0.08197 | $0.08226 |
| All project runtime sources (tokens) | 30,292 | 19,834 | **19,576** |
| HTTP contract tests passed | 15/15 | 15/15 | 15/15 |
| Median time to list 100 tickets | 0.848 ms | **0.422 ms** | 0.452 ms |

**Scope changes the result.** With `o200k_base`, AILang uses 39.3% fewer tokens than Python and 42.6% fewer than TypeScript for the application rules, routes and fields. Include the shared web and SQL files and those savings fall to 2.5% and 2.9%. Include the Go host and interpreter and AILang has the most source tokens.

The cost estimate prices the final files once at $4.50 per million output tokens. We measured 11,520 local HTTP requests. We have yet to measure model generation time, first-pass accuracy or the cost of getting a model to produce passing code.

[Method and limitations](docs/measurement.md) · [Raw timings](results/http_raw.csv) · [Per-file counts](results/tokens_by_file.csv) · [Tokenizer settings](bench/TOKENIZERS.md)

## Verify and reproduce

Run `make verify` with Python 3.12 to audit the recorded data offline. Run `make reproduce` to build the servers, execute the tests, time 12 rounds and count tokens with four tokenizers. This requires the native build tools, Python 3.12, Node.js 24, npm and network access for locked dependencies.

New measurements go to `artifacts/local/`. The [reference data](results) stays intact. Latency depends on the host and load. See [how to reproduce the study](docs/measurement.md#reproduce-or-audit-the-data) for smaller checks and custom prices.

## Explore the project

| Goal | Start here |
| --- | --- |
| Write programs or prompt an agent | [Core syntax](docs/core.md) · [Web primitives](docs/language.md) · [LLM guide](docs/llm-guide.txt) |
| Understand the API | [curl walkthrough](docs/API.md) · [OpenAPI 3.1](docs/openapi.json) · [Request flow](docs/architecture.md) |
| Run or debug the app | [Local guide](docs/local.md) · [Troubleshooting](SUPPORT.md) · [Security](SECURITY.md) |
| Contribute | [Contributor guide](CONTRIBUTING.md) · [Code of conduct](CODE_OF_CONDUCT.md) · [Open issues](https://github.com/leandro-jm/ai-lang/issues) |
| Follow the research | [Roadmap](ROADMAP.md) · [Changelog](CHANGELOG.md) · [Citation metadata](CITATION.cff) |

## Related research

- [SimPy — AI Coders Are Among Us](https://arxiv.org/abs/2404.16333) examines how programming language grammar affects generation efficiency.
- [Token Sugar](https://arxiv.org/abs/2512.08266) studies reversible abbreviations for recurring code patterns.
- [GramTrans](https://arxiv.org/abs/2510.02887) compares how code representations affect generation accuracy and length.
- [Gen-UI-Lang](https://doi.org/10.2139/ssrn.6384778) describes a compact language for generating user interfaces.

## License

AILang is available under the [MIT License](LICENSE). See [third-party notices](THIRD_PARTY_NOTICES.md) for the Go runtime, browser demo, fonts and development dependencies. To cite this work, include the commit and identify the measurement scope you used.
