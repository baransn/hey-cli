# TUI Keybindings and Mutt-like Navigation Plan

## Goal

Make `hey tui` a keyboard-first mail reader with:

1. Global, user-configurable application keybindings.
2. A less-like message reader with internal search.
3. A Mutt-like mail index with visible indices, jumps, paging, and local limits.

This plan is intentionally split into small sequential phases so targeted agents can implement one checkpoint at a time without re-deriving product decisions from the conversation.

## Branch and current state

Work is on:

```text
feature/tui-keybindings-navigation
```

It is based on `feature/ghostty-mail-reader`. Phases 1–8 are complete, manually accepted, and committed:

- configurable actions, global-only config, CLI tooling and doctor diagnostics;
- less-like reader scrolling and internal search;
- indexed mail lists, bounded jumps and Mutt-like local limits;
- shared Contacts/Screener navigation and complete picker/form/calendar/journal remapping;
- recoverable bundle/thread opens, staged bulk labels, complete selected Paper Trail moves,
  and server-authoritative reply recipients;
- a bounded local typed-message cache shared by CLI thread hydration and TUI thread opens,
  keyed only by server, linked account and message ID;
- bounded visible-row TUI prefetch with synchronous warm opens, foreground cancellation,
  account/source isolation and stable list mutation anchors;
- compact list/reader label presentation plus filtered, inline label membership and
  create-and-file reconciliation.

The cache handoff is in `06-local-message-cache.md`; the completed visible-row prefetch
handoff is in `07-visible-message-prefetch.md`; the completed label presentation and picker
handoff is in `08-tui-labels.md`. Do not reintroduce literal TUI actions, source-scoped
cache keys, unbounded cache I/O, or cache failures that turn a successful network read
into lost mail.

## Phases

1. [Keybinding foundation, configuration, CLI, and diagnostics](01-keybinding-foundation.md)
2. [Less-like reader navigation and search](02-reader-navigation-search.md)
3. [Indexed mail-list navigation and bounded jumps](03-indexed-list-navigation.md)
4. [Mutt-like local limit/filter](04-mail-list-limit.md)
5. [Remaining TUI contexts, documentation, reported mail bugs, and final hardening](05-complete-remapping-and-docs.md)
6. [Local message cache](06-local-message-cache.md)
7. [Visible message prefetch](07-visible-message-prefetch.md)
8. [TUI label presentation and workflow](08-tui-labels.md)

The phases are sequential. Do not run agents concurrently on adjacent phases because they touch the same routing and list models.

## Resolved product decisions

### Configuration

- Use the existing global JSON file:

  ```text
  ~/.config/hey-cli/config.json
  ```

- Store overrides under:

  ```json
  {
    "tui": {
      "keybindings": {
        "mail.reader.goto_top": ["g"],
        "mail.reader.goto_bottom": ["G"]
      }
    }
  }
  ```

- Repository-local `.hey/config.json` must never provide TUI keybindings.
- Values are arrays so actions can have aliases.
- Overrides replace an action's defaults.
- Unspecified actions inherit defaults.
- `[]` unbinds optional actions.
- Required actions reject `[]`. Reply Later is required and defaults to `R`.
- Unknown action names are errors.
- Invalid key spellings are errors.
- Same-active-context collisions are errors.
- Mutually exclusive contexts may reuse a key.
- Config changes require restarting the TUI initially.
- All configured aliases appear in help.
- Headers show only the primary alias.
- Ctrl+C and Escape are hardwired and cannot be configured.
- Text-input editing remains owned by Bubbles and is not configurable in this project.
- No multi-key sequences or Alt/Meta bindings in this project.
- Only actions implemented in a build appear in the action catalog.

### Reader behavior

Use standard less conventions:

| Action | Defaults |
|---|---|
| line down | `j`, Down |
| line up | `k`, Up |
| page down | Space, Page Down |
| page up | `b`, Page Up |
| half-page down | `d`, Ctrl+D |
| half-page up | Ctrl+U |
| top | `g` |
| bottom | `G` |
| forward | `f` |
| mark unseen | `u` |
| search | `/` |
| next match | `n` |
| previous match | `N` |
| horizontal movement | `h`/Left, `l`/Right |

- Page-down at the bottom does nothing.
- No next/previous-thread reader command yet.
- Search is literal, case-insensitive substring search.
- Search covers subject, sender, body, and attachment filenames—not dates.
- Highlight all matches and distinguish the selected match.
- Search wraps.
- `n`/`N` navigate matches.
- Empty `/` clears search.
- Leaving a thread clears search.
- Show `Top`, `Bot`, or scroll percentage plus match position in a status line.
- Do not use an external pager for the primary experience. The internal viewport already provides scrolling and highlight primitives and preserves TUI actions and Ghostty graphics. An optional external-pager action may be considered later.

### Mail-list behavior

Final default vocabulary:

| Action | Defaults |
|---|---|
| next/previous row | `j`/`k`, Down/Up |
| first visible row | `g` |
| loaded bottom | `G` |
| page down/up | Page Down/Page Up (and configurable aliases) |
| jump to visible index | `;` |
| local limit | `l` |
| Reply Later | `R` |

Existing actions that collide with this vocabulary must move to new defaults during the relevant phase while remaining configurable. Prefer explicit, documented bindings over preserving hidden conflicts. In particular:

- lowercase `l` becomes limit;
- lowercase `g`/`k` can no longer remain label/collection action defaults once list navigation lands;
- Reply Later defaults to uppercase `R` and is required.

Mail-list navigation applies to:

- Imbox
- Feed
- Paper Trail
- Reply Later
- Set Aside
- Bubble Up
- labels
- collections
- server-search result lists

Contacts and Screener should receive the same navigation vocabulary in Phase 5.

Indices:

- are one-based;
- describe the visible filtered projection;
- exclude rows hidden under the Imbox cover;
- are displayed when width permits;
- may hide automatically on narrow terminals;
- always have a compact `current/total` status fallback.

Jumping:

- opens with `;` by default;
- requires Enter in v1 for deterministic behavior with cursor pagination;
- fetches up to ten additional pages;
- Escape cancels the prompt/fetch;
- target beyond true end lands on the last row;
- page cap reached before target lands on the last loaded row and reports progress;
- repeating the jump continues from there;
- live refresh application is held during the prompt/fetch and status says updates are waiting.

`G` means the bottom of loaded rows. It triggers one additional page load if available, but the cursor stays at the old loaded bottom. Press `G` again to move to the newly loaded bottom.

Page movement should preserve the selected row's relative screen position where possible.

When an Imbox has an active local limit, `L` selects every loaded, reachable row in the filtered projection in one keypress. Covered and limit-hidden rows are not selected. `e` then marks the full visible selection seen, not only the row under the cursor. The existing `mail.navigation.labels` default currently occupies `L`; it must move to a nonconflicting documented default when `mail.list.select_all` is added.

### Limit/filter behavior

- `/` remains the existing HEY server search and is not modified.
- `l` opens a local Mutt-style limit prompt for the current mail source.
- Filtering is local and instantaneous over loaded rows.
- Status must state the field/query and loaded-row scope.
- Empty limit or Escape clears the active limit.
- Initial field is `subject`.
- Tab cycles forward and Shift+Tab backward through:

  ```text
  subject → sender → summary → date → labels → collections → all
  ```

- `all` means all listed metadata fields, not message bodies.
- Full-body discovery remains the existing HEY server search.
- Matching is case-insensitive substring with whitespace-separated terms combined by AND.
- Dates use plain text matching against the displayed local date.
- Filters are scoped per source and preserved for the TUI session.
- Opening a thread and returning preserves filter and cursor.
- Live refreshes immediately update the filtered projection.
- Multi-selection survives when selected rows are temporarily filtered out.
- Indices renumber the filtered projection like Mutt.
- This project does not add list-level find-next/find-previous yet. `n`/`N` are reader-search actions only.

## Resolved operator-reported mail bugs

Phase 5 reproduced and closed the reports without attributing them to the navigation work:

- Bundle postings now resolve their topic through `app_bundle_url`; a posting with no topic
  gets a bounded notice, and any failed detail read returns to a usable list.
- CLI and TUI replies use `Entries().NewReply` from `hey-sdk/go` v0.28.0, so HEY removes the
  acting user, aliases, catch-alls and redelivery contacts.
- Label membership is staged with Space, discarded with Escape and committed with Enter over
  the complete selected-ID set. Mixed state and partial failure are explicit.
- A selected Imbox Paper Trail action sends every selected posting ID in one request and only
  removes rows after success.

## Architecture principles

### Named actions, never global string substitution

Use stable action names such as:

```text
mail.reader.goto_top
mail.reader.mark_unseen
mail.list.limit
mail.list.jump
```

A key resolves to an action inside an active context. The same key may mean different things in mutually exclusive contexts.

### Input precedence

1. Hardwired Ctrl+C emergency behavior.
2. Hardwired Escape behavior appropriate to the active form/detail.
3. Active text input or modal.
4. Active detail/reader context.
5. Active list/section context.
6. Global application context.

### Global-only safety boundary

TUI bindings include destructive application actions. Never read them from repository-local configuration. A checkout must not be able to remap a navigation key to trash, spam, or move.

### Ordinary CLI resilience

A malformed `tui.keybindings` section must:

- prevent `hey tui` from opening;
- fail `hey config keys validate`;
- appear as an error in `hey doctor`;
- not prevent unrelated commands such as `hey box`, `hey compose`, or `hey journal` from running.

### Dynamic discoverability

The resolved keymap is the source of truth for:

- input routing;
- bottom help;
- section header shortcuts;
- box header shortcuts;
- CLI action catalog.

Do not maintain separate literal keys for behavior and help.

### Lazy-loading discipline

Mail lists use cursor pagination. Never assume total count is known. New features must preserve the existing separate request lanes for:

- user-requested top-page reads;
- page-below reads;
- live refreshes;
- server searches.

### Terminal safety

Continue to honor the repository's terminal safety model. User configuration is local but still validate it. HEY metadata and message bodies remain untrusted. New status strings that include sender data, subjects, labels, or query text must use the existing sanitizers and width bounds.

## Agent workflow

Each phase agent must:

1. Read `AGENTS.md`, `STYLE.md`, this file, and its phase file completely.
2. Inspect current work before editing; do not overwrite another phase's uncommitted work.
3. Add or update same-package tests for every behavior.
4. Update README examples when CLI commands change.
5. Update `.surface` for new commands or flags:

   ```bash
   make update-surface
   ```

6. Update byte-exact help tests if root help changes.
7. Run the full contribution gate:

   ```bash
   export PATH="$(go env GOPATH)/bin:$PATH"
   make check
   ```

8. Build the test binary:

   ```bash
   make build
   ```

9. Stop at a substantial, testable checkpoint and hand control to the operator. Do not update the phase plan's completion/handoff status while the implementation is still uncommitted.
10. If operator testing finds problems, fix them, rerun the gate and build, and return the checkpoint for testing again.
11. After the operator explicitly says testing is complete and approves the result, commit the coherent implementation, tests, and user-facing documentation to git **before editing the phase plan document**. The phase plan must never describe approved code as complete but uncommitted.
12. Only after that code commit exists, update the phase plan with the operator's result, the exact implementation commit SHA, final validation, changed-file and design context, and any remaining work. Commit this handoff-only plan update separately so the next agent starts from a clean, durable state.
13. Hand off to the next phase only after both commits are present and `git status` contains no phase work.
14. Leave `.pi/` untracked and untouched.

## Completion criteria

The project is complete when:

- every application action outside text editing is represented by a named action;
- global config remapping updates routing and help consistently;
- invalid configs are diagnosed without breaking unrelated CLI commands;
- reader navigation/search behaves as specified;
- all mail lists support indices, paging, bounded jumps, and limits;
- remaining sections and pickers use the action layer;
- documentation includes the schema and complete action catalog;
- each phase passes `make check`.
