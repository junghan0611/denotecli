# Contributing to denotecli

## Scope and workflow

Denotecli is a command-line interface for working with Denote and Org-mode collections. It builds a single Go binary using only the standard library. The source lives in `denotecli/`; use `./run.sh build`, `test`, `showcase`, `cover`, or `bench` from the repository root.

- Treat the CLI and its documented JSON as public interfaces. Keep successful output compatible: add fields rather than reinterpreting existing ones, and use `omitempty` for optional fields unless the schema requires a key. Return explicit errors rather than silently choosing a result or losing data.
- Exercise write commands against temporary fixtures, never an active note collection. Add regression tests that verify both reported results and on-disk state.
- Run `./run.sh test` and inspect `./run.sh showcase` before shipping. Use `./run.sh cover` to find missing behavioral checks, not as a substitute for them.
- Update the README after changing the implementation. At every release, verify its commands, examples, and compatibility notes against the release candidate. Keep CHANGELOG entries separate from installation or deployment instructions.
- Use the configured commit workflow. Do not push without explicit authorization.

## Output contracts

### Creation and modification timestamps

`date` identifies creation, not modification. `#+hugo_lastmod:` is the explicit modification timestamp. Where exposed by `search`, `list`, `day`, and `read`, retain both representations:

| Field | Example | Use |
| --- | --- | --- |
| `lastmod` | `2026-05-18` | Day-level comparison |
| `hugo_lastmod` | `[2026-05-18 Mon 09:09]` | Original value, including hour and minute |

Keep source facts available in JSON so clients do not have to reparse Org files. A consumer that retained only the date once incorrectly marked an earlier same-day commit as newer than a later note update.

### Abstracts

Both forms of `read` expose the abstract callout before the first heading as `{kind, title, body}`, along with the description when present. A plain quote is not an abstract, and a callout below the first heading remains part of the body.

### Agenda and legacy projections

`agenda` exposes journal bodies and agent stamps without replacing the legacy `day` or `timeline-journal` projections. The `days` array is in ascending order and includes empty days with `journal: null` and `stamps: []`. Agent stamps belong only in `days[].stamps`; their sources are `botlog/agenda/*__agenda_*.org`. In `day`, `datetree` remains a single legacy `*diary*.org` source object or `null`, never an array. Journal entry `todo`, `body`, and `blocks` are additive fields.

Regression coverage lives in `json_contract_test.go` (empty arrays and CLI validation), `abstract_test.go` (timestamps and callout boundaries), `agenda_test.go` (bodies, stamps, ranges, and legacy shape), and `collision_test.go` (creation and ID lookup).

## Maintainer and downstream boundaries

The README and tests are the public contract; no personal note collection is needed to build, test, or contribute. Maintainers with access to the steward note should use its stable ID, `20260222T090000`: `denotecli read 20260222T090000 --outline`. Consult the source under `~/org/botlog/`, not a potentially stale export. For a substantive contract change, update the existing note's history and current report; update `#+hugo_lastmod:` only for substantive changes, not history entries alone. Do not commit the note collection. Use `NEXT.md` for temporary handoffs.

The `agent-config` denotecli skill and `sorge/sweep.py` are downstream consumers. Coordinate contract changes with them. `./run.sh build <DIR>` can write to arbitrary destinations; do not use it to install a binary into another repository. The receiving project owns its deployment and provenance checks (for example, `agent-config` uses `setup:build` and `.provenance.json`).
