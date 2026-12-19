# Changelog

## Unreleased

## v2026.12.19 — Safe tag renames (CLI 0.9.1)

### Fixes

- `rename-tag` and `--dry-run` now reject occupied destinations and colliding rename plans before applying any changes. Actual publication also refuses to replace a destination that appears after validation. A missing `--dirs` value is an error, not a fallback to the default note collection.
- Front-matter updates are staged instead of truncating the original note. Read-only sources that would need a content change are refused. Late failures report already-applied paths or incomplete cleanup; a batch is not a transaction. Renaming paths requires filesystem hard-link support.
- Successful JSON keeps the same fields and path meanings. Added process-level regression checks using temporary collections. Thanks to Juanjo and Eolgae for the detailed [#2 report](https://github.com/junghan0611/denotecli/issues/2).

### Documentation

- Rewrote contributor guidance in English, removed outdated archived material, and checked the README's installation, usage, and testing instructions against this release.

## v2026.12.13 — Denote ID collision safety

### Fixes

- `create` no longer overwrites an existing note. Concurrent `denotecli create` calls targeting the same directory and second cannot both create notes with the same ID. A collision exits with `id in use` instead of reporting success.
- `read`, `read --outline`, and `graph` now report `ambiguous id` and the matching paths when distinct notes have the same requested ID. Overlapping search roots do not make a single note ambiguous.
- The Denote ID format and successful JSON are unchanged. The creation guarantee is limited to the destination directory and does not coordinate with independent writers. Thanks to Juanjo for the report and minimal reproduction in [#1](https://github.com/junghan0611/denotecli/issues/1).

## v2026.9.11 — 에이전트가 읽는 Denote 문

### Features

- Added `agenda` day, Monday–Sunday week, and inclusive range views with journal bodies, TODO state, speaker blocks, and multi-file agent stamps.
- Added `day` and `timeline-journal` views across daily and weekly journals, legacy datetrees, and created or explicitly modified notes.
- Added structured search, full-text and heading search, outline reads, backlinks, Korean–English keyword mapping, note creation, and tag governance.
- Added Denote signature parsing and preserved identifiers, front matter, links, descriptions, abstracts, and full-resolution `hugo_lastmod` stamps in JSON.

### Reliability

- Kept existing JSON keys additive, empty collection results as `[]`, and `day.datetree` as its legacy object-or-null contract.
- Rejected unknown flags instead of silently applying defaults and indexed header titles and filetags alongside filename metadata.
- Shipped a Go standard-library-only single binary with fixture, integration, JSON-contract, and showcase coverage.
