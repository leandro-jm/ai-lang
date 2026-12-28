# Write your first AILang program

Build a queue that returns the IDs of urgent maintenance tickets. Then change the urgency threshold from 60 to 30 minutes and check that high-priority tickets still qualify immediately.

You'll need a POSIX shell, `mktemp`, and Go 1.23 or later. Run the commands in order from the repository root in one shell session. The CLI runs locally without a database, web server, or model.

## 1. Build the CLI and write two functions

Keep the binary, program, and tests in a fresh temporary directory.

```sh
work=$(mktemp -d)
(cd ailang && go build -o "$work/ail" ./cmd/ail)

cat > "$work/queue.ail" <<'AIL'
urgent(t)=t.high||t.minutes>=60
main(d)=map(filter(d.tickets,t,urgent(t)),t,t.id)
AIL
"$work/ail" check "$work/queue.ail"
```

Each line defines one function. The CLI passes a JSON value to `main` as `d`. Read the nested calls from the inside out. First, `filter` binds each ticket to `t` and keeps it if `urgent(t)` is true. Then `map` takes the ID of each remaining ticket, preserving input order.

The check should report `"functions":2` and `"passed":0`. With no test file, `check` compiles the program without running any examples.

## 2. Run the program

```sh
cat > "$work/input.json" <<'JSON'
{"tickets":[
  {"id":1,"high":false,"minutes":30},
  {"id":2,"high":true,"minutes":5},
  {"id":3,"high":false,"minutes":60}
]}
JSON
"$work/ail" run "$work/queue.ail" "$work/input.json"
```

Ticket 2 qualifies by priority and ticket 3 by age. Ticket 1 is still below the threshold.

```json
{"ok":true,"result":[2,3]}
```

## 3. Test the rule and inspect its callers

A test pairs an `input` with the exact value you expect from `main`. Leave out the CLI's `ok` and `result` wrapper. These examples cover an empty queue, high priority, and a ticket exactly at the current threshold.

```sh
cat > "$work/tests.json" <<'JSON'
[
  {"input":{"tickets":[]},"expected":[]},
  {"input":{"tickets":[{"id":2,"high":true,"minutes":5}]},"expected":[2]},
  {"input":{"tickets":[{"id":3,"high":false,"minutes":60}]},"expected":[3]}
]
JSON
"$work/ail" check "$work/queue.ail" "$work/tests.json"
"$work/ail" focus "$work/queue.ail" urgent
```

Look for `"passed":3`. The `focus` command returns the definition of `urgent` and lists `main(d)` in `neighbors` because it calls `urgent` directly.

## 4. Change one function

The first three tests would also pass with the old threshold. Use two tickets one minute apart to check the new boundary, and keep a young high-priority ticket to catch a change that drops the priority rule.

```sh
cat > "$work/boundary.json" <<'JSON'
[
  {"input":{"tickets":[{"id":1,"high":false,"minutes":29}]},"expected":[]},
  {"input":{"tickets":[{"id":1,"high":false,"minutes":30}]},"expected":[1]},
  {"input":{"tickets":[{"id":2,"high":true,"minutes":5}]},"expected":[2]}
]
JSON
"$work/ail" edit "$work/queue.ail" 'urgent(t)=t.high||t.minutes>=30' \
  "$work/boundary.json" "$work/updated.ail"
"$work/ail" check "$work/updated.ail" "$work/tests.json"
"$work/ail" run "$work/updated.ail" "$work/input.json"
```

The final result now includes ticket 1.

```json
{"ok":true,"result":[1,2,3]}
```

`edit` preserves the function signature and writes a new file only if all supplied tests pass. The original program stays intact. To repeat an edit, choose a fresh output filename. If a check fails, the `test` field identifies the first failing case, counting from 1.

For a larger example, run the [triage program](../ailang/examples/triage/queue.ail) with its [sample input](../ailang/examples/triage/input.json). It excludes closed tickets and labels the rest.

```sh
"$work/ail" run ailang/examples/triage/queue.ail ailang/examples/triage/input.json
```

See the [core reference](core.md) for expression syntax or the [web application guide](language.md) to turn a rule into an HTTP handler.
