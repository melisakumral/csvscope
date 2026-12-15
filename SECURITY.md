# Security policy

## Supported versions

Only the latest release receives fixes.

## Reporting a vulnerability

Please open a private security advisory on GitHub
(Security tab, "Report a vulnerability") instead of a public issue. Include
the version, the steps to reproduce and the impact you observed. You will get
a reply within a week.

## Design notes

- csvscope only reads the files it is given; it never modifies them.
- `csvscope serve` listens on 127.0.0.1 by default and refuses any other
  address unless `-allow-remote` is given.
- Every API request needs the access token (header `X-Csvscope-Token`,
  `Authorization: Bearer`, or the `token` query parameter used by the event
  stream). Tokens are compared in constant time. A random 128-bit token is
  created when none is given.
- The dashboard shows example values from the file, including whole problem
  rows. Treat the dashboard address like the data itself.
- Responses carry `Cache-Control: no-cache`, a restrictive
  Content-Security-Policy and `X-Frame-Options: DENY`.
- Memory is bounded: per-column sketches, a capped duplicate hash set
  (`-max-dup-keys`) and capped example lists, so a hostile file cannot grow
  the process without limit through its number of rows.
