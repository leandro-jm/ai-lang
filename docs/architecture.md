# AILang and OnCall architecture

The [AILang engine](../ailang/engine) evaluates functions. The [OnCall program](../ailang/oncall.ail) defines the ticket rules, screen, and routes. The [Go service](../ailang/platform/service.go) supplies the authenticated user, clock, and database operations for each request.

## How a request reaches the database

The native server and browser demo run the same service in separate environments. Each uses its own SQLite adapter and database.

```mermaid
flowchart TD
    UI["OnCall web UI"] -->|"Native HTTP"| Server["Go HTTP server"]
    UI -->|"Browser demo"| Bridge["In-tab fetch bridge"]
    Server --> Service["Go platform service"]
    Bridge --> Service
    Service -->|"Call handler"| App["AILang engine running oncall.ail"]
    App -->|"Named query or write"| Service
    Service -->|"Native"| Native["System SQLite"]
    Service -->|"Browser"| Browser["sql.js"]
    Native --> Disk["oncall.db"]
    Browser --> Storage["Browser local storage"]
```

At startup the host opens the database and applies [schema.sql](../db/schema.sql). The service loads the [SQL catalog](../db/queries.json), compiles the program, and evaluates `main(null)` once. The returned manifest supplies the UI definition and route table. The service checks for duplicate routes and verifies that each application handler takes one argument.

### Follow a ticket update

Suppose two administrators read version 1 of ticket 9. Each sends a `PUT /api/tickets/9` request with `version` set to 1.

1. The service matches the route, verifies the bearer token, and parses the request body. It starts a SQLite transaction with `BEGIN IMMEDIATE` and calls `edit(d)`. The record `d` contains `id`, `user`, `now`, `ui`, and `body`.
2. OnCall checks that `d.user` is `admin` and validates the fields with `fits`. The handler calls `exec("update", args)`. The service looks up the SQL by name and the adapter binds the values.
3. The first update matches an unarchived row with the requested ID and version. SQLite increments the version to 2. A trigger records the new state in `events`. OnCall reads the updated ticket and returns `[200,{ticket:...}]`. The service commits.
4. The second update matches zero rows. OnCall checks whether the ticket is still visible. A stale version returns HTTP 409. A missing or archived ticket returns HTTP 404. The service rolls back in either case.

The service serializes requests on a single connection. The version check also protects against stale edits made minutes apart. Runtime errors, database errors, and non-2xx responses roll back open transactions. A detail request reads the ticket and its history in one transaction. Try the conflict example in the [API walkthrough](API.md).

## Trust boundaries

- **Client input.** The service limits request bodies to 16,384 bytes and rejects bodies on GET requests. The host handles login, logout, and session expiry. Application handlers receive the authenticated username. OnCall enforces write permissions, so every new write handler needs an authorization check.
- **Application and SQL.** Treat the program, schema, and query catalog as trusted deployment files. The service supplies the engine with a callback for named operations. It allows `query` for registered `SELECT` statements and `exec` for registered writes on non-GET routes. A handler can access any permitted catalog entry. Review the catalog and handler together.
- **Local data.** The native server listens on loopback. In the browser demo, the user controls the WebAssembly runtime, demo credentials, and local database. Tabs can overwrite one another's saved copies. Anyone with direct write access to the database can alter the history. Use fictional data.

## Where to make changes

| Path | Responsibility |
| --- | --- |
| [ailang/engine](../ailang/engine) | Parser, name and arity checks, evaluator, resource limits, and editing operations |
| [ailang/cmd/ail](../ailang/cmd/ail) and [ailang/examples](../ailang/examples) | Standalone CLI and sample programs. The CLI evaluates `main` with database operations disabled. |
| [ailang/oncall.ail](../ailang/oncall.ail) | UI manifest, routes, validation, urgency, and write permissions |
| [ailang/platform](../ailang/platform) and [ailang/storage](../ailang/storage) | Request handling, sessions, transactions, and native SQLite bindings |
| [ailang/cmd/server](../ailang/cmd/server), [ailang/cmd/browser](../ailang/cmd/browser), and [demo](../demo) | Native HTTP entry point, WebAssembly entry point, and browser bridge |
| [db](../db) and [web](../web) | Shared SQL, sample data, and browser interface |
| [python](../python) and [typescript](../typescript) | Independent servers implementing the same API. Both load [web/config.json](../web/config.json). |
| [tests](../tests), [bench](../bench), and [results](../results) | Cross-server tests, measurement scripts, and recorded results. See [measurement and limitations](measurement.md). |

## Adding an endpoint to count unarchived tickets

To add a read-only endpoint without loading every ticket, add a `countActive` entry to [db/queries.json](../db/queries.json) with the SQL value `SELECT COUNT(*) AS total FROM tickets WHERE archived=0`. Append `["GET","/api/tickets/count","countActive"]` to the list in `routes()`. Add this function on its own line in [oncall.ail](../ailang/oncall.ail).

```text
countActive(d)=[200,query("countActive",[])[0]]
```

The aggregate returns one row even when the count is zero. The handler returns that row as a JSON object. The existing `:id` route accepts only positive decimal IDs, so it cannot match `count`.

Restart the native server to reload the manifest and catalog. Rebuild the browser demo to include the new files. For parity across servers, implement the route in Python and TypeScript, update the [OpenAPI specification](openapi.json), and add [HTTP tests](../tests/http_tests.py) for both roles, unauthenticated access, and counts before and after archiving.

For a first program, start with the [CLI tutorial](tutorial.md). The [core reference](core.md) and [web application guide](language.md) cover the language and its database primitives.
