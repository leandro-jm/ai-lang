# OnCall local API

Start the server, then run these examples in order in the same Bash session. You'll need curl and Python 3. The walkthrough creates a maintenance ticket, updates it, simulates a version conflict, and archives the ticket. The [OpenAPI 3.1 specification](openapi.json) includes schemas and sample responses for each operation.

## Sign in and list tickets

The examples use the default demo port and administrator password. If you changed `PORT` or `ADMIN_PASSWORD`, substitute your values. To try the read-only requests, sign in as `viewer` with the password set in `VIEWER_PASSWORD`. The default is `oncall-viewer`. Use `admin` for the rest of the walkthrough.

```bash
api=http://127.0.0.1:8080/api
json='Content-Type: application/json'
token=$(curl -fsS -H "$json" "$api/login" \
  -d '{"user":"admin","password":"oncall-admin"}' \
  | python3 -c 'import json, sys; print(json.load(sys.stdin)["token"])')
auth="Authorization: Bearer $token"
curl -w '\n' -fsS -H "$auth" "$api/config"
curl -w '\n' -fsS -H "$auth" "$api/tickets"
```

The server keeps sessions in memory for eight hours. Restarting the server ends all sessions. The `items` array contains every unarchived ticket, including completed tickets. The UI handles search and filtering. An open or in-progress ticket is urgent if it has high priority or is at least 60 minutes old.

## Create and update a ticket

Send UTF-8 JSON with a request body of at most 16,384 bytes. Include every key shown below. Use an empty string (`""`) for `owner` if the ticket has no assignee and for `description` if there are no details. Set `priority` to `normal` or `high`.

The server trims leading and trailing whitespace before counting Unicode code points.

| Field | Minimum length | Maximum length |
| --- | ---: | ---: |
| `title` | 1 | 100 |
| `site` | 1 | 80 |
| `owner` | 0 | 60 |
| `description` | 0 | 1,000 |

```bash
new_ticket='{"title":"Replace light bulb","site":"Building B","priority":"normal","owner":"","description":""}'
id=$(curl -fsS -H "$auth" -H "$json" -d "$new_ticket" "$api/tickets" \
  | python3 -c 'import json, sys; print(json.load(sys.stdin)["ticket"]["id"])')
url="$api/tickets/$id"
curl -w '\n' -fsS -H "$auth" "$url"
```

A successful creation returns HTTP 201 with `status` set to `open` and `version` set to 1. Fetching a ticket by ID returns `ticket` and `history`. The most recent version comes first in `history`. Timestamps count whole seconds since the Unix epoch.

```bash
update='{"title":"Replace light bulb","site":"Building B","priority":"normal","owner":"Lia","description":"","status":"doing","version":1}'
curl -w '\n' -fsS -X PUT -H "$auth" -H "$json" -d "$update" "$url"
```

A `PUT` request must include every editable field and the version you last read. Valid values for `status` are `open`, `doing`, and `done`. The first successful update returns version 2.

To simulate a concurrent edit, send the same request again with version 1. Expect HTTP 409 with `{"error":"conflict"}`. Fetch the current ticket and review the changes before reapplying your edit.

```bash
curl -w '\n' -siS -X PUT -H "$auth" -H "$json" -d "$update" "$url"
curl -w '\n' -fsS -H "$auth" "$url"
```

## Archive the ticket and sign out

If the test ticket is still at version 2, send that version in the `DELETE` request body. The server returns `{"ok":true}` and keeps the ticket history in the database. The next `GET` returns HTTP 404. Signing out revokes the token.

```bash
curl -w '\n' -fsS -X DELETE -H "$auth" -H "$json" -d '{"version":2}' "$url"
curl -w '\n' -siS -H "$auth" "$url"
curl -w '\n' -fsS -H "$auth" -H "$json" -d '{}' "$api/logout"
unset token auth
```

## Errors

| HTTP | `error` field | What to do |
| --- | --- | --- |
| 400 | `invalid` | Check the JSON syntax, missing or extra fields, invalid values, and NUL characters. Send GET requests without a body. |
| 401 | `unauthorized` | Check your credentials and obtain a valid token. |
| 403 | `forbidden` | Sign in as `admin` to create, update, or archive tickets. |
| 404 | `not_found` | Check the method and route. Use a positive decimal ID with no leading zeros. The ticket may already be archived. |
| 409 | `conflict` | Fetch the ticket again and compare versions before updating or archiving it. |
| 413 | `too_large` | Reduce the request body to 16,384 bytes or less. |
| 500 | `internal` | Check the server logs and the current ticket state before retrying a change. |
