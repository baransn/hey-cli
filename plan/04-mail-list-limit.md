# Phase 4: Mutt-like Local Mail-list Limit

[Previous: Indexed list navigation](03-indexed-list-navigation.md) · [Back to plan](PLAN.md) · [Next: Complete remapping and docs](05-complete-remapping-and-docs.md)

## Prerequisite

Phase 3 is committed and `contentList` has a visible-projection abstraction rather than assuming the cursor directly indexes every backing posting.

## Objective

Add a local, instantaneous Mutt-style limit for the current mail source without changing HEY server search.

## Actions

Add:

```text
mail.list.limit          l
mail.list.clear_limit    optional/unbound unless a nonconflicting default is chosen
```

`/` continues to invoke the existing server-side HEY search exactly as before.

## Limit prompt

- `l` opens a compact prompt over the current list.
- Initial field is `subject` for a new limit.
- Existing source limit reopens with its current field and query.
- Input updates the projected list immediately while typing.
- Tab cycles forward.
- Shift+Tab cycles backward.
- Enter accepts and closes the prompt.
- Escape clears the active limit and closes the prompt.
- Enter with an empty query clears the active limit.
- Text editing remains owned by Bubbles.

Field cycle:

```text
subject
sender
summary
date
labels
collections
all
```

## Matching

- Case-insensitive.
- Split query on whitespace.
- Every term must match (AND).
- Each term may match anywhere in the selected field.
- `all` searches all listed metadata fields.
- Do not hydrate or search message bodies.
- Dates match plain text against the same local-date presentation used by the list.

Field definitions:

- `subject`: posting/thread name, with a sensible fallback if absent.
- `sender`: alternative sender name, creator name, and creator email.
- `summary`: posting summary.
- `date`: displayed local date/time text.
- `labels`: folder names.
- `collections`: collection names.
- `all`: concatenation/logical union of the above.

All metadata is already sanitized when `mail.Posting` is built; do not reintroduce raw SDK values.

## Projection model

Keep one authoritative backing list of loaded postings. The filter creates a visible projection over it.

Requirements:

- cursor is a visible index;
- display indices renumber visible rows;
- covered rows remain excluded;
- selected IDs remain selected when hidden by the limit;
- clearing the limit restores rows and selections;
- selected posting ID should stay under the cursor when it still matches;
- otherwise clamp to the nearest visible row;
- mutations operate on posting IDs/raw backing indices, not projection positions;
- paging appends to the backing list then recomputes the projection;
- live refresh replaces/splices backing rows then recomputes the projection;
- no matching rows gives a clear empty-filter state rather than the ordinary empty-box wording.

## Per-source state

Store a limit per source for the TUI session. Source identity includes kind and ID so a folder and box with the same numeric ID do not collide.

Server search results need their own limit state, scoped to the active search query or reset when a new server query runs.

Switching away and back restores:

- field;
- query;
- cursor posting when still present;
- filtered indices.

No persistence across TUI restarts in this phase.

## Lazy loading disclosure

Filtering is only over loaded rows. Status must make that explicit:

```text
12/47 · limit subject: invoice · 87 loaded
0/0 · limit sender: alice · 87 loaded
```

Do not automatically fetch the entire mailbox to satisfy a local limit.

Normal near-bottom paging may continue based on the backing list, but prevent a restrictive filter from automatically reading every page forever merely because few rows match. Define and test a bounded rule, for example:

- while the prompt is open, do not auto-fill through unlimited pages;
- after acceptance, only ordinary cursor-driven paging fetches more;
- appending a page may add matching rows to the projection.

## Live updates

- While the limit prompt is open, hold live refresh application and show `updates waiting`.
- After close, apply/retry the pending refresh.
- With an active accepted limit, refreshed/new rows immediately enter or leave the projection according to the filter.
- Preserve cursor by posting ID where possible.

## Interaction with search and reader

- `/` remains server search.
- `l` in server-search results applies a local limit to loaded search matches.
- Opening a thread and returning preserves the active limit and cursor.
- Reader `/`, `n`, and `N` are unrelated reader-body search actions.
- No list-level `n`/`N` find mode in this project.

## Help and status

Help uses all configured aliases from the action map.

Status examples:

```text
23/40 · limit subject: invoice · 87 loaded
0/0 · limit labels: receipts · 87 loaded
23/40 · limit all: quarterly alice · updates waiting
```

Query and metadata must be sanitized and width-bounded.

## Tests

- field cycling both directions;
- subject default;
- case-insensitive substring;
- multi-word AND;
- every field definition;
- `all` field;
- date local formatting;
- no body hydration;
- empty/escape clears;
- per-source state;
- server-search result limit state;
- visible index renumbering;
- cover interaction;
- cursor preservation/clamping;
- hidden selection survival;
- mutation on a projected row updates correct backing posting;
- append and live-refresh projection updates;
- held live refresh during prompt;
- no infinite auto-pagination under restrictive filters;
- dynamic help/remapping;
- narrow and empty status rendering.

## Acceptance criteria

- `l` provides a fast Mutt-like limit over loaded rows.
- The server `/` search is unchanged.
- Filtered indices and actions always target the displayed posting.
- Selection and live updates remain correct.
- Scope limitations are visible to the user.
- `make check` passes.

## Commit

Suggested commit title:

```text
Add local limits to TUI mail lists
```
