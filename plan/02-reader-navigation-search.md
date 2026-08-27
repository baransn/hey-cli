# Phase 2: Less-like Reader Navigation and Search

[Previous: Keybinding foundation](01-keybinding-foundation.md) · [Back to plan](PLAN.md) · [Next: Indexed list navigation](03-indexed-list-navigation.md)

## Prerequisite

Phase 1 is committed and the TUI routes reader actions through the resolved action map.

## Objective

Make the open-message reader behave like a modern internal less pager while preserving TUI actions, Ghostty image support, and safe rendering.

Do not invoke `$PAGER` for normal reading. The internal viewport is the source of truth.

## Completion and handoff

**Phase 2 is complete, manually accepted, and committed.** The operator tested the implementation and reported that it looks good.

Implementation commit:

```text
dfeda5f Add less-like TUI reader navigation
```

The commit is on `feature/tui-keybindings-navigation` after the Phase 1 commit `c794585`. It also updates the workflow in `plan/PLAN.md`: after operator testing, implementation code must be committed before a phase plan is updated, and the handoff-only plan update is committed separately before the next agent starts.

### What landed

- Configurable reader actions for line, page, half-page, top, bottom, horizontal, search, next-match, and previous-match navigation.
- Literal case-insensitive internal search over thread/entry subjects, sender names and addresses, rendered bodies and summaries, and attachment filenames. Dates, separators, attachment types/sizes, and other chrome remain visible but unsearchable.
- ANSI-aware, grapheme-aware highlighting using visible terminal-cell coordinates while preserving the original rendered content. All matches are highlighted, the selected match is distinct, `n`/`N` wrap, and the viewport reveals the selected result.
- A Bubbles text-input modal for `/`. Empty Enter clears; Escape preserves the active query; loading another thread or leaving the reader clears all reader-search state.
- A reusable optional `viewStatus` provider consumed by the root model. The reader reports `Top`, `Bot`, or percentage plus match/query state, with sanitization and width bounding.
- Root layout accounting for the status row, including dynamic transitions into and out of a reader without another terminal resize.
- Reader help generated from all resolved aliases, with common unmodified actions before modifier chords.
- Coalesced searchable document spans, keeping containment checks proportional to searchable fields rather than visible graphemes.

### Design context to preserve

- `internal/tui/reader_search.go` owns the search document, visible-coordinate index, highlighting, and query modal. Do not replace it with search over one stripped arbitrary string: field boundaries are how dates and attachment metadata stay excluded.
- Entry rendering in `internal/tui/mail.go` writes searchable and unsearchable pieces explicitly. Sender addresses are shown beside names so address matches can be highlighted. Attachment rendering sits beside document construction for the same reason.
- Search goes through the existing modal/input-capture path, so global key handling cannot steal text-editing keys. Existing modal precedence and hardwired Escape/Ctrl+C rules are unchanged.
- Existing reader mutations (`u`, `f`, `r`, `p`), attachment actions, Kitty image content, safe Markdown rendering, and terminal sanitization remain on their existing paths.
- Search state is cleared before a newly loaded topic is installed and on reader exit. Escape from the search prompt alone does not clear or replace the active query.
- `TestModelResizesForReaderStatusWithoutAnotherTerminalResize` covers opening and leaving the reader at several widths without an intervening `WindowSizeMsg`.

Files in the implementation commit:

```text
internal/tui/attachments.go
internal/tui/keymap_test.go
internal/tui/mail.go
internal/tui/mail_test.go
internal/tui/reader_search.go
internal/tui/reader_search_test.go
internal/tui/section_view.go
internal/tui/tui.go
internal/tui/tui_test.go
internal/tuikeymap/keymap.go
plan/PLAN.md
```

There are no SDK, dependency, CLI surface, or README changes in this phase.

### Validation

Completed after the final status-layout regression and searchable-span coalescing changes:

```text
go test ./internal/tui ./internal/tuikeymap   # passed
make test                                    # passed
make check                                   # passed
make build                                   # passed
git diff --check                             # passed
```

The environment initially lacked `golangci-lint` on `PATH`. The pinned v2.11.1 binary was installed at `/tmp/hey-cli-tools/golangci-lint`, and the successful full check used:

```bash
PATH="/tmp/hey-cli-tools:$PATH" make check
```

A later agent can reuse that path if it still exists or install the pinned tools with `make tools`.

### Next agent

Begin [Phase 3: Indexed mail-list navigation and bounded jumps](03-indexed-list-navigation.md). Phase 2 has no known remaining implementation work. Do not modify or stage the unrelated untracked `.pi/` directory.

## Reader actions and defaults

Add these actions to the working catalog:

```text
mail.reader.line_down          j, down
mail.reader.line_up            k, up
mail.reader.page_down          space, pgdown
mail.reader.page_up            b, pgup
mail.reader.half_page_down     d, ctrl+d
mail.reader.half_page_up       ctrl+u
mail.reader.goto_top           g
mail.reader.goto_bottom        G
mail.reader.left               h, left
mail.reader.right              l, right
mail.reader.search             /
mail.reader.search_next        n
mail.reader.search_previous    N
```

Existing action defaults remain:

```text
mail.reader.forward            f
mail.reader.mark_unseen        u
mail.reader.reply              r
mail.reader.paper_trail        p
```

Every action is configurable under the Phase 1 rules.

## Scrolling behavior

Use viewport methods programmatically rather than its fixed internal keymap:

- one line up/down;
- full page up/down;
- half page up/down;
- `GotoTop`/`GotoBottom`;
- horizontal movement retained because it already exists, even though wrapped mail rarely needs it.

At bottom, another page-down does nothing.

Do not add numeric repeat counts or next/previous-thread navigation.

## Internal search

### Query interaction

- `/` opens a reader-search prompt.
- Query is literal case-insensitive substring.
- Empty submission clears search.
- Escape closes the prompt without replacing the active query; if product testing prefers clear-on-Escape, change only with explicit operator approval.
- Leaving the thread clears search state.
- Search wraps.
- `n` selects the next match.
- `N` selects the previous match.

### Searchable fields

Search:

- thread/entry subject;
- each sender name and email address;
- rendered body text;
- attachment filenames.

Do not search dates in this phase.

### Highlighting

- Highlight all matches.
- Distinguish the selected match.
- Navigate the viewport so the selected match is visible.
- Ensure matches in ANSI-styled rendered content map correctly to visible text.

The Bubbles viewport has `SetHighlights`, `HighlightNext`, and `HighlightPrevious`, but verify its byte-offset expectations with ANSI content before relying on it. Add tests with:

- styled headings and links before a match;
- Unicode before and inside a match;
- multiline content;
- attachment filenames;
- multiple messages in one thread.

If viewport highlighting cannot correctly map stripped text offsets through ANSI, build an explicit visible-text-to-rendered-offset mapping or render a search-highlighted document. Do not accept highlights that land on the wrong text.

### Search document structure

Prefer a small reader document/search index structure over searching one arbitrary concatenated ANSI string. Each searchable block should know:

- entry/message identity;
- field kind;
- visible text;
- location in rendered content.

This makes future section jumps and image placement easier.

## Status line

Introduce a reusable optional status provider for views rather than baking reader status into the root model.

Reader status examples:

```text
Top
42%
Bot
42% · match 3/8 · search: return request
```

Requirements:

- one compact line directly above the help bar;
- content height accounts for it;
- `Top` at top, `Bot` at bottom, percentage otherwise;
- active query sanitized and width-bounded;
- match position shown when search is active;
- no status line when not useful only if that does not cause distracting viewport height jumps. Prefer a stable one-row status while in a reader.

## Help

Reader help must be generated from resolved aliases and include the new actions. Because all aliases are requested, wrapping is acceptable, but keep common actions ordered before modifier chords.

## External pager decision

Do not add an external pager in this phase. Reasons:

- suspending/restoring Bubble Tea and alternate-screen state;
- preserving Ghostty Kitty placements;
- losing reply/unseen/Paper Trail/attachment actions;
- inconsistent OSC 8 support;
- disconnected metadata and body searching.

An optional future `mail.reader.open_external_pager` action can be considered separately.

## Tests

- standard defaults and remapped equivalents;
- `g` top and `G` bottom;
- line/page/half-page movement;
- page-down at bottom no-op;
- `u` remains mark unseen, Ctrl+U scrolls up;
- `f` remains forward;
- horizontal movement retained;
- literal case-insensitive search;
- subject/sender/body/attachment matches;
- dates excluded;
- all matches highlighted;
- `n`/`N` wrap;
- empty query clears;
- leaving reader clears;
- status Top/percentage/Bot and match count;
- ANSI and Unicode highlight correctness;
- dynamic help honors aliases.

## Acceptance criteria

- A long email can be navigated entirely with standard less keys.
- Search finds and highlights all requested fields without unsafe output or misplaced highlighting.
- Existing reader mutation keys retain their meanings.
- Status accurately describes scroll and search position.
- `make check` passes.

## Commit

Suggested commit title:

```text
Add less-like TUI reader navigation
```
