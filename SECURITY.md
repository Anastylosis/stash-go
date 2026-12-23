# Security Policy

## What the client looks after

stash-go holds a Stash API key in memory and sends it only to the server it was
given:

- it is scrubbed from error text, along with the query of any URL there, which
  can carry the key or a signature. `errors.Unwrap` gives the original error,
  unscrubbed;
- it does not follow a redirect to another host, and a query is not sent there.

What Stash answers is data from its library, often scraped: treat titles, URLs
and paths as untrusted. An API key gives full rights on the server, plugins
included.

## Reporting a vulnerability

Report it privately with
[**Report a vulnerability**](https://github.com/Anastylosis/stash-go/security/advisories/new)
under the repository's Security tab; only the maintainers see it. Please do not open a
public issue for anything exploitable. There is no bug bounty program.
