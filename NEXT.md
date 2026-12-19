# RAIL — Current position

- [x] **1. Publish and verify v2026.12.19 (CLI 0.9.1)**
- [ ] **2. Follow up on #2 and triage separate CLI findings** ← CURRENT: feedback and triage

# NOW

- Current: [v2026.12.19](https://github.com/junghan0611/denotecli/releases/tag/v2026.12.19) is public at `327215b`; fix `1bca73d`, process tests `9fa1dfa`. Full tests, showcase, targeted race tests, vet, and `--version` passed. Statement coverage does not include the independently executed CLI.
- Next: Keep [#2](https://github.com/junghan0611/denotecli/issues/2) open for reporter feedback. Triage the independent CLI findings separately, using temporary collections.
- Outside #2: Temporary fixtures reproduced punctuation-only `create` leaving a file on failure, negative `read --offset` panicking, and some missing flag values being swallowed. Do not encode these as expected behavior.
- Verification boundary: Use temporary fixtures for write-command regressions; downstream installations are separate from the source release.
