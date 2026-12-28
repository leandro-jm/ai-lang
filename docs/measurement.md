# What the experiment measures

We measured the size of the finished OnCall source files and the response time of three working HTTP servers. The results below come from the English version of the app, tested on December 28, 2026. Changing the UI copy, comments and sample data changes the token counts. Use the figures here when citing this version.

## How much code would a model need to write?

The answer depends on what is already available. If a team already has the server, UI and database, it only needs to supply the rules and screen definition. Building the entire system from scratch also requires the interpreter and adapters.

| Scope in `o200k_base` tokens | AILang | Python | TypeScript |
| --- | ---: | ---: | ---: |
| Rules, routes and form fields as shipped | 705 | 1,162 | 1,228 |
| Same files after compaction | 705 | 1,012 | 992 |
| Shared web and database files | 17,053 | 17,053 | 17,053 |
| App with an existing server | 17,758 | 18,215 | 18,281 |
| App including server and adapters | 22,480 | 19,834 | 19,576 |
| All project runtime sources including the AILang interpreter | 30,292 | 19,834 | 19,576 |

[The counting script](../bench/tokens.py) reads each UTF-8 file separately, including comments, formatting and final newlines. It sums the counts within each scope. The [file inventory](../results/tokens_by_file.csv) includes SHA-256 checksums. See the [tokenizer settings](../bench/TOKENIZERS.md) and [complete results](../results/tokens.json) for all four tokenizers.

### Where the difference comes from

- **Rules and screen definition.** We counted [oncall.ail](../ailang/oncall.ail) for AILang. For each baseline we counted [app.py](../python/app.py) or [app.ts](../typescript/app.ts) together with [config.json](../web/config.json). The AILang manifest defines the equivalent screen and names the session handlers. The AILang interpreter and host implement some validation and dispatch behavior that the baselines implement in application code. Both syntax and these built-in operations contribute to the savings.
- **Shared files.** The HTML, CSS and JavaScript total 15,975 tokens. The schema, sample data and SQL queries add 1,078. These five files account for 96.0% of the AILang app when the server is already available. They explain why the 39.3% and 42.6% reductions in application-specific code shrink to 2.5% and 2.9% for the app as a whole.
- **Runtime sources.** The final row adds each project's server and database adapter, plus the 7,812-token AILang interpreter inherited in part from 0.3. This counts distributed source code, including work done in earlier releases. The totals exclude third-party dependencies, standard libraries, SQLite itself, CPython, Node.js, tests, documentation, build artifacts, the optional CLI and the browser-only demo bridge.

### Does formatting explain the savings?

[The compaction script](../bench/compact.py) leaves the already compact AILang file unchanged. It removes unnecessary whitespace from Python, TypeScript and the UI configuration while preserving names, types and literal values. It checks both syntax trees, checks JSON equivalence and repeats the HTTP tests in a temporary copy. It makes no attempt to find the shortest possible encoding.

After compaction, AILang uses 30.3% fewer tokens than Python and 28.9% fewer than TypeScript for the rules, routes and fields. Adding the unchanged web and database files brings the totals to 17,758, 18,065 and 18,045 tokens respectively. See the [compaction report](../results/compact.json).

## What would one generation pass cost?

We used the same example rates as the original experiment, based on the [GPT-5.4 mini pricing page](https://developers.openai.com/api/docs/models/gpt-5.4-mini) consulted on December 20, 2026. The calculation uses $0.75 per million uncached input tokens and $4.50 per million output tokens. We use `o200k_base` as a local approximation. Both rates are configurable.

```text
USD = (input_tokens × 0.75 + output_tokens × 4.50) / 1,000,000
```

| Estimated output cost in USD | AILang | Python | TypeScript |
| --- | ---: | ---: | ---: |
| Rules, routes and form fields | $0.00317 | $0.00523 | $0.00553 |
| App with an existing server | $0.07991 | $0.08197 | $0.08226 |
| All project runtime sources | $0.13631 | $0.08925 | $0.08809 |

Reading the [265-token AILang guide](llm-guide.txt) once adds $0.00019875 in input cost. The table excludes prompts, reasoning tokens, tools, retries and cache effects. One correction could consume the 457 or 523 output tokens saved on the app. We made no paid generation calls and recorded no inference timings. A model study would need to track all attempts up to a passing implementation, including first-pass success. These estimates also exclude maintenance, hosting and energy.

## How fast did the servers respond?

| Operation | AILang p50 / p95 (ms) | Python p50 / p95 (ms) | TypeScript p50 / p95 (ms) |
| --- | ---: | ---: | ---: |
| List 100 tickets | 0.848 / 1.555 | 0.422 / 0.626 | 0.452 / 0.789 |
| Read one ticket and its history | 0.235 / 0.382 | 0.139 / 0.265 | 0.219 / 0.416 |
| Create a ticket | 0.850 / 2.277 | 0.820 / 2.496 | 0.814 / 1.779 |
| Update a ticket | 0.771 / 2.409 | 0.813 / 2.045 | 0.794 / 1.921 |

Lower values indicate faster responses. AILang had the slowest median for the list query in all 12 rounds. It had the lowest pooled median for updates, beating Python in 7 rounds and TypeScript in 9. Its 95th percentile for updates was the highest. Small median differences can hide substantial variation between rounds and slower requests.

### Workload and timing

[The benchmark](../bench/http_bench.py) ran 12 rounds, using each of the six possible server orders twice. Each process opened its own temporary SQLite file with WAL and `synchronous=FULL`. We started with eight sample tickets, created 92 more and edited the same ticket twice. Each operation had 15 warm-up iterations. We archived the extra warm-up tickets before timing the reads.

The client alternated between listing 100 tickets and fetching a single ticket with three events. It then sent pairs of POST and PUT requests for new tickets. We checked response statuses, JSON contents and matching body sizes across implementations. After each server stopped, a fresh database connection verified the stored tickets and history.

A Python client sent one request at a time over a persistent HTTP/1.1 connection to 127.0.0.1. A monotonic clock measured the interval from starting the request to receiving the last response byte. The interval excludes client-side JSON encoding, response parsing and validation, process startup, authentication, warm-up and UI rendering.

Each operation produced 960 samples per implementation, for 11,520 requests in total. We pooled the samples without discarding outliers. The p50 is the median. The p95 is the 912th value in ascending order.

### Environment and limits

All servers ran on the same Linux x86-64 host. AILang used Go 1.25.5 with SQLite 3.46.1 through C. Python 3.12.16 used SQLite 3.55.0. Node.js 24.24.0 ran TypeScript with SQLite 3.54.1. The servers share the schema and queries, but differ in database versions, adapters, allocation patterns and execution models. These results apply to the tested implementations and workload.

The experiment leaves memory use, peak throughput, wide-area network latency, simultaneous users, cold starts and model generation speed unmeasured. The [HTTP tests](../results/http_tests.json) cover eight competing edits, injected failures, history and persistence across restarts.

To audit the results, compare the [raw samples](../results/http_raw.csv), [round summaries](../results/http_rounds.csv) and [pooled statistics](../results/http_summary.json). Run `python3 tests/verify_results.py` from the project root to recompute the percentiles and verify file hashes.

## Reproduce or audit the data

Run the commands from the project root. Start with a clean checkout of the version whose numbers you want to reproduce. For the original environment, see the runtime versions above. The build requires GNU Make, Go, a C compiler, system SQLite, Python, Node and npm.

| Command | What it does | Output |
| --- | --- | --- |
| `make verify` | Recompute statistics, verify input files, check token totals, costs and test outcomes using Python only | Console |
| `make audit` | Also rebuild compact TypeScript, run all four tokenizers and exercise the verifier with damaged copies | Console |
| `make smoke` | Run a small end-to-end check with 36 timed requests | `artifacts/smoke/` |
| `make bench` | Run the tests and record 12 rounds of local HTTP timings | `artifacts/local/` |
| `make compact` | Count original code, compact the app files and rerun the HTTP tests | `artifacts/local/` |
| `make reproduce` | Combine both full runs and independently recount the resulting files | `artifacts/local/` |

`make verify` needs only Make and Python. Its offline checks validate the format of the compact TypeScript hash. Use `make audit` to recompute that hash and the per-file token counts. For a direct Python-only check, run `python3 tests/verify_results.py`.

Use a separate directory when comparing runs. This example checks the fixed source counts and preserves all timing samples.

```sh
make reproduce OUT=artifacts/run-a
diff -u results/tokens_by_file.csv artifacts/run-a/tokens_by_file.csv
python3 tests/verify_results.py --results artifacts/run-a --recount
```

To explore a different price per million tokens, install the locked tokenizer dependencies and write the new scenario separately.

```sh
make token-deps
python3 bench/tokens.py --input-price 1 --output-price 6 --output artifacts/alternative
```

Changing source files can legitimately break the stored hash comparison. Archive the exact commit with each study. To update a published experiment, follow the [maintainer checklist](maintainers.md). The short run checks the pipeline and should never be used to rank implementations.
