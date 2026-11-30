# ADR-0002: Apache License 2.0, with a NOTICE that points to the original

- **Status:** Accepted
- **Date:** 2026-11-30
- **Deciders:** Igor Artasevych

## Context

Homelander started under the MIT License. The owner wants it to stay a plain open tool: anyone may
use it, change it, run it as a paid service or keep their changes closed. What should not happen is
someone presenting the project as their own work, with no trace of where it came from.

MIT keeps only a copyright line inside the license text, which is easy to lose in a fork.

All dependencies are under permissive licenses (MIT, BSD, ISC, Apache-2.0), so any of the options
below is compatible with them.

## Options

1. **Stay on MIT.** Shortest text; attribution is just the copyright line.
2. **Apache-2.0.** Permissive like MIT, plus: a `NOTICE` file that every redistribution must carry,
   changed files must be marked, no rights to the project's name, and an explicit patent grant.
3. **AGPL-3.0.** Forces anyone who runs a changed version as a network service to publish the
   changes. Rejected: the owner is fine with closed commercial forks.

## Decision

Apache-2.0 (option 2). `NOTICE` names Homelander and links the original repository. The web app
shows a small "Powered by Homelander" link: at the bottom of the built-in home page and the resident
cabinet, and as the last line of the admin panel's user menu. Pages an agent writes carry their own
"Powered by homelander-bot" link.

## Consequences

- Release archives and the Docker image ship `LICENSE` and `NOTICE` next to the binary.
- Anyone who redistributes Homelander or a fork must keep `NOTICE`, mark changed files and must not
  call their fork Homelander.
- A fork run only as a hosted service, never redistributed, owes nothing: no permissive license can
  require attribution there. The footer link is a courtesy that most people keep, not an obligation.
- Contributions are accepted under Apache-2.0 too (section 5 of the License).
