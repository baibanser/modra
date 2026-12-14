# Security Policy

## Supported versions

| Version | Supported |
| --- | --- |
| 0.8.x | Yes |
| 0.7.x and earlier | No |

Pre-1.0 releases receive fixes on the latest minor line only.

## Reporting a vulnerability

Do not open a public issue for security problems. Report them privately through
GitHub Security Advisories for the repository (`Security` -> `Report a
vulnerability`).

Please include:

- the affected package, version (`modra.Version` or the git commit);
- a minimal reproduction or description of the impact;
- whether the issue is reachable through the HTTP stack, console commands,
  database layer, session/auth, queue, or scheduler.

We will acknowledge the report, investigate, and coordinate a fix and
disclosure in the advisory.

## Scope notes

- Examples and `spikes/` are demonstration code and use development-only
  defaults; do not deploy them unchanged.
- Security hardening items that need API or behavior changes are tracked for
  the v0.8 audit; until then, report suspected issues through the process
  above.
