# Running OnCall locally

Use the repository root as the working directory for all commands in this guide. The [architecture overview](architecture.md) explains the difference between the native server and the browser demo.

## Native server

Use Go 1.25.5, a C compiler, Make and the system SQLite library. On Linux, the adapter links against `libsqlite3.so.0`. From the repository root, run the following command.

```sh
make run
```

Open [http://127.0.0.1:8080](http://127.0.0.1:8080) and select **Administrator**. Create a ticket, assign it, then change its status to **Done**. Open the ticket again to see both versions in its history. Sign out and choose **Viewer** to try read-only access.

The demo starts with eight fictional tickets. You can also reopen, prioritize and archive tickets, search by text, sort the queue and filter it by status or priority. Press Ctrl+C to stop the server. The SQLite file `oncall.db` keeps your changes across restarts.

The Go module has no external Go dependencies. The SQLite adapter includes linker settings for Linux and macOS. We tested the native build on Linux x86-64. On Windows, use a Linux distribution in WSL with the same build tools. Rebuild on the target architecture.

## Compare the servers

Run `make build` if you have not built the binaries yet. Start each server in a separate terminal from the repository root. Use a different port and database file for each process.

```sh
PORT=8080 DB_PATH=ail.db ./bin/ailang
PORT=8081 DB_PATH=py.db python3 python/server.py
PORT=8082 DB_PATH=ts.db node typescript/server.ts
```

The baselines use Python 3.12 and Node.js 24 with native TypeScript and SQLite support. Node may print an experimental SQLite warning. All three servers run without a model or an API key. Follow the [curl walkthrough](API.md) or explore all eight operations in the [OpenAPI specification](openapi.json).

| Environment variable | Default | Purpose |
| --- | --- | --- |
| `PORT` | `8080` | Listen on this port on 127.0.0.1 |
| `DB_PATH` | `oncall.db` | Create or open a writable SQLite file |
| `ADMIN_PASSWORD` | `oncall-admin` | Set the password for `admin` |
| `VIEWER_PASSWORD` | `oncall-viewer` | Set the password for `viewer` |

The demo buttons always use the default passwords. Use the sign-in form if you change them. Sessions expire after eight hours or when the server restarts. SQLite inserts each sample ticket only once per ID. Archiving keeps the ticket and its history in the database and hides them from API queries.

## Run the browser demo

```sh
make demo
python3 -m http.server 8090 --bind 127.0.0.1 --directory demo/dist
```

Open [http://127.0.0.1:8090](http://127.0.0.1:8090). The demo runs AILang in WebAssembly and SQLite through sql.js. A browser script handles the UI's API requests locally. The HTTP benchmarks use the three native servers.

The browser saves a copy of the database in local storage. Use one tab at a time because tabs can overwrite each other's changes. Reloading keeps your data and prompts you to choose a role again. Clearing site data removes the browser's copy. Use a server for shared data.

## Limitations

This local experiment uses demo accounts. Use fictional data. Before any production deployment, review authentication, transport security, user isolation, backups, retention and monitoring. The history records application changes. Anyone with direct write access to the database can alter it. The list endpoint returns every active ticket, and the interpreter caps memory for individual values and limits evaluation work. Add pagination for larger databases. The concurrent edit test checks data integrity under contention. It does not measure capacity under load.

See [troubleshooting](../SUPPORT.md) for common setup problems.
