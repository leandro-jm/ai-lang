# Getting help

Start with the [first program](docs/tutorial.md), [local server instructions](README.md#run-oncall), [API walkthrough](docs/API.md) or [benchmark methodology](docs/measurement.md).

| Symptom | First check |
| --- | --- |
| Go cannot link SQLite | Use a C compiler and system SQLite. Linux needs `libsqlite3.so.0`. On macOS install the Command Line Tools. Use `make cli` if you only need the language. |
| Address already in use | Start with `PORT=8091 make run`, then open the matching port. |
| Login fails after changing a password | Enter the new password in the form. The demo buttons always use the original credentials. |
| Changes from another server appear | Restart each server with its own `DB_PATH`. To start with a fresh dataset, select a new filename. |
| Node rejects TypeScript or SQLite | Check `node --version` and use Node.js 24 for server and browser tests. |
| Browser demo is blank | Rebuild with `make demo`. Serve `demo/dist` over HTTP. Check that the WebAssembly files load. |
| Chromium executable missing | Follow the [browser setup](CONTRIBUTING.md#browser-tests) or set `CHROMIUM_PATH`. |
| Recorded file hash differs | Check the current commit and your local edits. Use `make reproduce` for a new run. The original measurements correspond to the original source bytes. |

Search [existing issues](https://github.com/leandro-jm/ai-lang/issues) before opening a new one. Share the commit, command, operating system, runtime versions and a minimal example. For a possible vulnerability, follow [SECURITY.md](SECURITY.md) privately.
