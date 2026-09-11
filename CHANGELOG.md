# Changelog

## Unreleased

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
