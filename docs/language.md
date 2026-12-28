# Building web applications with AILang 0.4

AILang 0.4 retains the [Core 0.3 syntax](core.md). A web application returns its manifest from `main(d)`. The platform evaluates the manifest once before accepting requests.

The manifest contains a `ui` object and a `routes` list. Each route specifies an HTTP method, a path, and a handler name. An optional `:id` at the end of a path matches a positive decimal integer with no sign or leading zeros. The reserved handlers `@login` and `@logout` use the built-in session service.

Each route handler receives a record `d` with the fields `ui`, `user`, `now`, `id`, and `body`. The `now` field counts seconds since the Unix epoch. The platform trims leading and trailing whitespace from text fields in ticket requests. Each handler returns a two-element list containing an HTTP status code and a JSON object. An error response includes the key `error`.

## Example from OnCall

```text
urgent(t,d)=t.status!="done"&&(t.priority=="high"||d.now-t.created_at>=60*d.ui.urgentMinutes)
show(t,d)=merge(t,{urgent:urgent(t,d)})
queue(d)=[200,{items:map(query("list",[]),t,show(t,d))}]
```

The `urgent` function uses the threshold from the UI configuration. An open or in-progress ticket is urgent if it has high priority or its age reaches that threshold. With the default of 60 minutes, the Go test checks tickets aged 3,599, 3,600, and 3,601 seconds.

## Application primitives

| Primitive | Behavior |
| --- | --- |
| `merge(a,b)` | Returns a new record. If a key occurs in both records, the value from `b` wins. |
| `put(a,k,v)` | Copies record `a` and sets the string key `k` to `v` in the copy. |
| `fits(obj,rules)` | Requires exactly the keys in `rules`. The rule `"id"` requires a positive integer. The pair `[min,max]` sets inclusive bounds on string length in Unicode code points. A list of strings specifies the allowed values. Strings containing NUL are invalid. |
| `query(name,args)` | Runs a registered `SELECT` statement with the supplied parameters and returns a list of records. |
| `exec(name,args)` | Runs a registered SQL statement in a write route. An `INSERT` returns the new row ID. An `UPDATE` returns the number of affected rows. |
| `after(a,b)` | Evaluates `a` and then `b`, returning the value of `b`. Stops at the first error. |

## Database access and transactions

The SQL catalog in `db/queries.json` is a trusted deployment file. The application selects statements by name and never accepts SQL from form inputs.

The service starts SQLite write transactions with `BEGIN IMMEDIATE`. A runtime error, database error, or HTTP response outside the 2xx range rolls back the transaction. The service reads a ticket and its history in the same transaction.

The AILang server serializes access to its database connection. The SQL `WHERE` clause checks the expected version so that only one edit to a given version can succeed. A version conflict returns HTTP 409.

## Inspecting and editing a program

Run the commands below from the repository root. The first checks the OnCall program. The second displays the urgency rule and the signatures of directly related functions. The third prints the manifest without opening the database.

```sh
./bin/ail check ailang/oncall.ail
./bin/ail focus ailang/oncall.ail urgent
echo null | ./bin/ail run ailang/oncall.ail
```

The next example changes the urgency threshold in the standalone triage program to 30 minutes. The `edit` command checks the new rule against six test cases and writes the updated program to a temporary directory. The final command runs the checks again on the saved file.

```sh
base=ailang/examples/triage
out=$(mktemp -d)
./bin/ail edit "$base/queue.ail" "$(cat "$base/valid.patch")" "$base/checks.json" "$out/new.ail"
./bin/ail check "$out/new.ail" "$base/checks.json"
```

The CLI's pure mode disallows database operations. Functions that query the database require the service or an explicit implementation of the effects interface. The examples supplied to `check` and `edit` verify the return value of `main`. For route changes, also run the HTTP test suite.

Restart the server after changing the program. To change the threshold across all three OnCall implementations, update `urgentMinutes` in both `screen()` and `web/config.json`, then adjust the boundary tests.
