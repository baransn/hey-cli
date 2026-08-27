# Phase 2: Less-like Reader Navigation and Search

[Previous: Keybinding foundation](01-keybinding-foundation.md) · [Back to plan](PLAN.md) · [Next: Indexed list navigation](03-indexed-list-navigation.md)

## Prerequisite

Phase 1 is committed and the TUI routes reader actions through the resolved action map.

## Objective

Make the open-message reader behave like a modern internal less pager while preserving TUI actions, Ghostty image support, and safe rendering.

Do not invoke `$PAGER` for normal reading. The internal viewport is the source of truth.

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
