# Security policy

## Report a vulnerability privately

Use [Report a vulnerability](https://github.com/leandro-jm/ai-lang/security/advisories/new) if private reporting is enabled. If the form is unavailable, contact [the maintainer](https://github.com/leandro-jm) through a published private contact channel. If no channel is listed, open an issue asking for a private contact **without including any vulnerability details**.

Include the commit, operating system, affected component, minimal steps using fictional data, observed behavior and likely impact. Omit credentials, access tokens, private tickets and database files. Please coordinate disclosure before sharing technical details publicly.

This is a pre-1.0 research project. Fixes target the current development branch. There is no long-term support schedule or guaranteed response time.

## Intended environment

- Run the servers on loopback with fictional data. The demo credentials are public. This project provides no hosted service, production identity provider, TLS endpoint or multi-tenant isolation.
- Use separate database files for each server. Session tokens live in server memory. SQLite files contain ticket data and history in clear text. An archive action retains both.
- The browser demo stores a database in local storage and implements both roles inside the tab. Anyone controlling that browser can read or alter the data. Clearing site storage deletes the local copy.
- Treat the AILang program, named SQL catalog, Go host, browser scripts and build files as trusted code. The interpreter's limits bound specific operations. They are insufficient for running untrusted submissions as a public service.
- Never commit real secrets, local databases, access tokens or unredacted request logs. If a real credential leaks, revoke it and remove it from all affected locations.

See [the architecture guide](docs/architecture.md) for the boundaries between the interpreter, host, browser and database.
