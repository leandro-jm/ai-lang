# Third-party notices

The [project license](LICENSE) applies to the original work in this repository. External components keep their own terms. The source archive excludes installed npm dependencies, compiled binaries, browser executables, model weights and tokenizer vocabularies.

## Runtime and demo

- Go supplies the compiler, runtime, standard library and the WebAssembly loader. The [Go license](ailang/GO-LICENSE.txt) accompanies the project. The demo build copies this notice alongside `wasm_exec.js`.
- Native builds link the system [SQLite library](https://www.sqlite.org/copyright.html). The Python and Node.js baselines use the SQLite versions provided by their runtimes.
- The browser demo uses [sql.js](https://github.com/sql-js/sql.js) 1.13.0. Its MIT license and author list are copied from the locked package to `demo/dist/SQLJS-LICENSE.txt` and `demo/dist/SQLJS-AUTHORS.txt`. Keep these files, the Go notice and the project license with any distributed demo.
- The benchmark report embeds subsets of [Inter](https://github.com/rsms/inter), copyright 2020 The Inter Project Authors, distributed under the [SIL Open Font License 1.1](https://openfontlicense.org/open-font-license-official-text/).

## Optional development dependencies

| Use | Packages | Source of exact versions |
| --- | --- | --- |
| Type checking and compaction | TypeScript, Node type definitions, undici-types | [TypeScript lockfile](typescript/package-lock.json) |
| Counting tokens | gpt-tokenizer, llama3-tokenizer-js, @lenml/tokenizer-qwen3 and @lenml/tokenizers | [Benchmark lockfile](bench/package-lock.json) |
| Browser tests | Playwright, playwright-core and optional platform dependencies | [Browser test lockfile](tests/browser/package-lock.json) |

The two locked lenML packages declare Apache-2.0 in package metadata and include MIT text in their LICENSE files. This repository ships their names, integrity hashes and derived counts. It does not redistribute their code or vocabularies. Confirm the upstream terms for libraries and tokenizer assets before bundling them separately. Browser downloads for Playwright are also separate from this project.
