# denotecli

**Search, read, and manage [Denote](https://protesilaos.com/emacs/denote) notes from the command line.**

One Go binary, no external dependencies, and JSON results for scripts and agents. Includes Korean–English keyword mapping. The [agent skill](https://github.com/junghan0611/agent-config/tree/main/skills/denotecli) is maintained separately in agent-config.

---

## What This Does

CLI that gives AI agents structured access to a [Denote](https://protesilaos.com/emacs/denote)/org-mode knowledge base.
Not just search — semantic navigation, Korean↔English bridging, tag governance, and knowledge graph traversal.

```bash
./run.sh build              # Build into ./denotecli/
./run.sh test               # Run the test suite
./run.sh showcase           # Visual search pattern check
./run.sh cover              # Coverage report
```

---

## Denote File Format

```
YYYYMMDDTHHMMSS[==SIGNATURE]--title-with-hyphens[__tag1_tag2].org
```

- **ID** = timestamp identifier with one-second precision; it should identify one note in a collection.
- **Signature** = optional alphanumeric code (`==5a2`, `==0za`), used for [Denote signatures](https://protesilaos.com/emacs/denote#h:4e9c7512-84dc-4dfb-9fa9-e15d51178e5d) (e.g. syntopicon/propaedia ordering)
- **Frontmatter**: `#+title:`, `#+date:`, `#+filetags:`, `#+identifier:`
- **Links**: `[[denote:YYYYMMDDTHHMMSS]]`

Examples:
```
20251107T082610--제목-하이픈-구분__tag1_tag2_tag3.org          # standard
20250904T075937==5a2--힣-ai-에이전트__agents_ai.org           # with signature
20250421T125513==0--†-syntopicon-신토피콘__metameta.org       # single-char signature
20251021T105353--simple-title.org                              # no tags
```

---

## Commands

### Search

```bash
denotecli search "에릭 호퍼" --tags bib --max 5       # title/tag/ID search
denotecli search-headings "양자역학" --level 1 --max 10 # heading search across all files
denotecli search-content "LSP 설정" --tags emacs       # full-text grep with tag filter
```

### Read

```bash
denotecli read 20250314T125213 --outline --level 2     # heading structure (TOC)
denotecli read 20250314T125213 --offset 41 --limit 20  # specific section by line range
```

### Navigate

```bash
denotecli graph 20250314T125213                         # outgoing + incoming links
denotecli keyword-map "이맥스"                          # Korean↔English tag mapping
denotecli keyword-map "emacs"                           # bidirectional
```

### Day / Timeline / Agenda

```bash
denotecli day 2023-02-22                               # journal, datetree, created and modified notes
denotecli day --years-ago 3                            # same calendar day three years ago
denotecli timeline-journal --month 2023-02            # monthly activity counts
denotecli agenda                                      # today's journal body and agent stamps
denotecli agenda 2026-09-11                           # one day
denotecli agenda 2026-09-11 --week                    # Monday–Sunday week containing the date
denotecli agenda --from 2026-09-07 --to 2026-09-13    # inclusive range
```

`denotecli day` returns these views:

| Field | Source | Meaning |
|---|---|---|
| `journal` | Daily or weekly note in `journal/` | Timed journal entries |
| `datetree` | Legacy `*diary*.org` reverse datetree | Entries and clock records |
| `notes_created` | Date prefix of the filename ID | Notes created that day |
| `notes_modified` | The note's `#+hugo_lastmod:` | Notes modified that day but created on another day |
| `years_ago` | System date | Number of years for the same month and day |

A note created and modified on the queried day appears only in `notes_created`. `notes_modified` uses the first `YYYY-MM-DD` in an explicit `#+hugo_lastmod:`, not filesystem mtime or `#+date:`.

Journal entries retain `time` and `text`; `todo`, `body`, and `blocks` are additive. `todo` is `"TODO"`, `"NEXT"`, `"DONE"`, or `null`. An entry with no blocks returns `[]`.

`day.datetree` remains one `{source, entries}` object or `null`, never an array. Agent stamps live only in `agenda`'s `days[].stamps`. `timeline-journal` returns monthly counts, not weekly bodies.

<a id="denotecli-agenda--하루주간-본문-payload"></a>

### `denotecli agenda` — detailed day and week views

Use `agenda` for detailed journal and stamp data.

| Invocation | Range |
|---|---|
| No arguments | Today |
| `DATE` | That day |
| `DATE --week` (date optional) | Monday through Sunday containing the date |
| `--from YYYY-MM-DD --to YYYY-MM-DD` | Inclusive range; both flags required |

Do not combine `DATE` or `--week` with a range. Dates are in ascending order, including empty days (`journal: null`, `stamps: []`).

- `journal` prefers the daily note in `journal/`, falling back to its weekly note.
- `stamps` reads `botlog/agenda/*__agenda_*.org` under each `--dirs` root. It extracts `from:` and sorts by time and source. The pattern excludes `__agenda.org` without a device suffix.
- `agenda` does not implement Org Agenda scheduling, deadlines, repeat rules, or custom TODO keywords. It does not merge legacy datetrees with stamps, render Org links, or summarize bodies.

**Example response (one day)**

```json
{
  "from": "2026-09-11",
  "to": "2026-09-11",
  "days": [
    {
      "date": "2026-09-11",
      "day_of_week": "Friday",
      "journal": {
        "source": "/home/.../journal/20260907T000000--2026-09-07__journal_week36.org",
        "format": "weekly",
        "entries": [
          {
            "time": "05:25",
            "text": "§entwurf ...",
            "todo": "TODO",
            "body": "이번브랜치 목표는 ...",
            "blocks": [
              {"kind": "user", "text": "이번브랜치 목표는 ..."},
              {"kind": "assistant", "text": "GLG, GPT-6 ..."}
            ]
          }
        ]
      },
      "stamps": [
        {
          "time": "14:15",
          "text": "agent-config: feat(agenda): ...",
          "from": "pi@oracle",
          "body": "",
          "tags": ["pi", "commit", "agentconfig"],
          "source": "/home/.../botlog/agenda/...__agenda_oracle.org"
        }
      ]
    }
  ]
}
```

- `body` spans from the timed heading to the next heading at the same or a higher level. It preserves subheadings and excludes planning timestamps and `:PROPERTIES:` drawers.
- `[!user]` and `[!assistant]` quotes also appear as structured `blocks`. The body retains their text and surrounding prose, without the quotation wrappers and markers.
- Org and Denote links remain as written; standard JSON escaping applies.

### Manage

```bash
denotecli create --title "Reading notes" --tags reading --dir ./test-notes
denotecli rename-tag --dirs ./test-notes --from llms --to llm --dry-run  # preview in a test collection
denotecli tags --top 20                                  # tag statistics
denotecli tags --suggest                                 # stem-based duplicate detection
```

### Renaming tags safely

`rename-tag` checks the entire plan before changing files. Start with `--dry-run` and point `--dirs` at the intended collection. Both modes reject occupied destinations and paths that multiple notes would rename to. An apply also refuses to replace a destination that appears after the check. The preview makes no changes; a successful preview lists source paths, and a successful apply lists resulting paths.

For a note with the old tag in both the filename and front matter, both are updated. If only one representation has the tag, the other is not synthesized. A front-matter edit respects read-only sources and stages the new contents before publishing. A path change requires filesystem hard-link support; it fails safely if that support is unavailable. Rewritten content preserves ordinary permission bits, not ownership, ACLs, or extended attributes.

Avoid editing the same notes with another writer during an apply. The batch is not a transaction: a late error exits nonzero and identifies any already-applied paths or unresolved cleanup. Verify the reported paths before retrying.

### ID collisions

- `create` never overwrites an existing file. Denote IDs have one-second precision. If the ID for the current second is already present directly in `--dir` or another `denotecli create` has claimed it there, the command exits 1 with `id in use` on stderr. Retry after the second changes if you need a new note. The ID check is not recursive or collection-wide and does not coordinate with Emacs or other writers that do not use the same claim.
- `read`, `read --outline`, and `graph` exit 1 with `ambiguous id` and the matching paths on stderr if the requested ID names distinct notes in the selected search roots. The same path discovered through overlapping roots is counted once. Check the paths or narrow `--dirs` to the intended collection; the commands do not rename or merge duplicate notes.
- Successful JSON and the ID format are unchanged. See [issue #1](https://github.com/junghan0611/denotecli/issues/1).

---

## Performance

Use `./run.sh bench` to benchmark the checkout. Full-text search and backlinks read note contents, so timing depends on the collection and filesystem.

---

## Install

```bash
git clone https://github.com/junghan0611/denotecli.git
cd denotecli
./run.sh build "$HOME/.local/bin"
"$HOME/.local/bin/denotecli" --version
```

Requires Go 1.25.6 or later (see `denotecli/go.mod`); no third-party Go dependencies. With no directory argument, `./run.sh build` writes the binary to `./denotecli/denotecli` in the checkout.

---

## Output

Successful data commands write JSON to stdout. Help, version output, and error diagnostics are text. Optional fields are omitted when the note does not carry them
(`signature`, `lastmod`, `hugo_lastmod`, `description`, `abstract`).

```json
{
  "id": "20250904T075937",
  "signature": "5a2",
  "title": "힣-ai-에이전트-편재성-기억-연결",
  "tags": ["agents", "ai"],
  "date": "2025-09-04",
  "lastmod": "2026-05-18",
  "hugo_lastmod": "[2026-05-18 Mon 09:09]",
  "description": "노트 한 줄 요약 (#+description:).",
  "path": "/home/.../meta/20250904T075937==5a2--힣-ai-에이전트-편재성-기억-연결__agents_ai.org"
}
```

### Creation date and modification time

`date` is the creation date (from `#+date:` or the Denote ID), not a modification timestamp. When a note has `#+hugo_lastmod:`, results can carry it in two forms:

| Field | Example | Use |
|---|---|---|
| `lastmod` | `2026-05-18` | Day-level comparison |
| `hugo_lastmod` | `[2026-05-18 Mon 09:09]` | Original timestamp for comparisons that need hours and minutes |

### `abstract`

`read` and `read --outline` expose the abstract callout before the first heading as structured data.

```org
#+begin_quote
[!abstract] 이 노트에 대하여

...본문...
#+end_quote
```

```json
"abstract": { "kind": "abstract", "title": "이 노트에 대하여", "body": "...본문..." }
```

- Plain quotes without a callout marker (`[!xxx]`) are not abstracts.
- Callouts below the first heading stay in the note body.
- `kind` preserves the callout marker's type, for example `abstract`, `note`, or `tip`.

---

## Testing

```bash
./run.sh test       # Unit, integration, and showcase tests
./run.sh showcase   # Example inputs and outputs
./run.sh cover      # Go statement coverage
```

**Showcase tests** (`go test -v -run TestShowcase`) print every search pattern with actual results — makes edge cases visible at a glance.

---

## Project Structure

```
denotecli/
├── run.sh                    # Build, test, showcase, cover
├── README.md
├── docs/
│   └── obsidian-cli-comparison.md
└── denotecli/                # Go source and tests (one package)
    ├── main.go               # CLI routing + flag parsing
    ├── parser.go             # Denote filename (with signature) + frontmatter + link parser
    ├── search.go             # Directory scanner + title/tag search
    ├── search_headings.go    # Heading search across all files
    ├── search_content.go     # Full-text content search
    ├── read.go               # Read by ID + outline extraction
    ├── resolve.go            # Shared ID lookup and ambiguity detection
    ├── graph.go              # Outgoing/incoming link traversal
    ├── keyword_map.go        # Korean↔English keyword mapping
    ├── create.go             # Note creation with Denote naming
    ├── rename_tag.go         # Batch tag rename (filename + frontmatter)
    ├── tags.go               # Tag statistics
    ├── tag_suggest.go        # Stem-based duplicate detection
    ├── day.go                # Day query (journal + datetree + notes)
    ├── agenda.go             # Agenda range (journal body + agent stamps)
    ├── timeline_journal.go   # Monthly journal timeline
    ├── stemmer.go            # Porter stemmer (embedded, no deps)
    └── *_test.go             # Unit, integration, and showcase tests
```

---

## Related Projects

| Project | Description |
|---------|-------------|
| [agent-config](https://github.com/junghan0611/agent-config) | AI agent configuration — denotecli SKILL.md managed here |
| [zotero-config](https://github.com/junghan0611/zotero-config) | Headless Zotero + **bibcli** (sister CLI for 8K+ bibliography) |

---

**Maintainer**: [@junghan0611](https://github.com/junghan0611) · **License**: Apache 2.0
