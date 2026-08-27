# Phase 4: Mutt-like Local Mail-list Limit

[Previous: Indexed list navigation](03-indexed-list-navigation.md) · [Back to plan](PLAN.md) · [Next: Complete remapping and docs](05-complete-remapping-and-docs.md)

## Prerequisite

Phase 3 is committed and `contentList` has a visible-projection abstraction rather than assuming the cursor directly indexes every backing posting.

## Objective

Add a local, instantaneous Mutt-style limit for the current mail source without changing HEY server search.

## Completion and handoff

**Phase 4 is complete, manually accepted, and committed.** The operator tested local limits and the expanded limited-Imbox select-all/mark-seen workflow and reported that both look good.

Implementation commit:

```text
590003b Add local limits to TUI mail lists
```

The commit is on `feature/tui-keybindings-navigation` after the Phase 3 handoff commit `13398a8`.

### What landed

- Configurable `mail.list.limit` (`l`), optional unbound `mail.list.clear_limit`, and limited-Imbox `mail.list.select_all` (`L`) actions.
- A Mutt-style bottom command line that filters the unchanged list immediately while typing. Tab and Shift+Tab cycle subject, sender, summary, date, labels, collections, and all; Enter accepts and Escape or empty Enter clears.
- Case-insensitive whitespace-term AND matching over loaded, sanitized posting metadata only, with subject fallback and the same local-date rendering used by list rows. No body reads or hydration were added.
- An authoritative backing-posting slice plus visible raw-index projection combining limits and the Imbox cover. Cursor movement, indices, mutations, paging, live refresh, and selection translate through that projection.
- Cursor preservation by posting ID, nearest-row fallback, filtered index renumbering, explicit no-match rendering, and survival of selections hidden by ordinary limit changes.
- Session-only state keyed by source kind+ID and separately by server-search query, restoring field, query, filtered rows, and cursor posting when revisiting a list.
- Status disclosure of field, sanitized query, loaded-row scope, and selection count, including narrow layouts and held live updates.
- Bounded lazy loading: prompt/passive fills cannot chase restrictive filters through every page; an ordinary navigation attempt may fetch one page, whose append recomputes the projection without chaining.
- Live refresh application held while the limit prompt is open, retaining `updates waiting` and the existing retry path.
- `L` replaces the selection with exactly the currently loaded, reachable filtered Imbox projection. Covered, limit-hidden, and previously hidden-selected rows are excluded. Repeating `L` on that exact set clears it; tests pin this toggle decision.
- `e` sends the complete selected posting-ID set in one mark-seen operation, updates all successful backing rows and sections together, settles the projection/cover, and clears selection. Failure retains the local rows and selection.
- The conflicting `mail.navigation.labels` default moved from `L` to configurable `7`, without weakening active-context collision validation.

### Design context to preserve

- `contentList.postings` is authoritative; `visibleRaw` maps visible positions to raw backing indices. Future list behavior must use `visibleCount`, `visiblePosting`, `rawIndexForVisible`, and `visiblePositionForRaw` rather than treating the cursor as a raw index.
- `listLimit.matches` is deliberately metadata-only. `all` is a logical union of listed fields for each term, not message bodies. Keep matching at the sanitized `mail.Posting` edge.
- Projection rebuilds preserve the cursor by posting ID when possible and choose the nearest backing row when that ID no longer matches. Appends, head refreshes, seen-state repartitioning, collection changes, and removals all rebuild the projection.
- An ordinary limit change preserves hidden selections. The explicit `L` operation is different: it replaces the selected set with the visible projection so bulk `e` cannot silently include rows outside what the reader selected all from.
- `toggleAllVisible` is intentionally a toggle only when the selected set exactly equals the projection. If hidden selections exist, the next `L` first replaces them with the visible set; a subsequent `L` clears.
- Bulk seen uses one SDK `Postings().MarkSeen` call and one `postingsSeenMsg`, not one mutation per row. Successful local updates happen only after the server succeeds; a failure leaves selection available for retry.
- Per-source state keys include `mail.Kind` and ID. Search state keys use the active server query. They are session-only and are reset with a new `mailView`/account context.
- Passive pagination stops under an active limit. Cursor-driven navigation, `G`, and bounded `;` jumps retain their explicit page-request behavior.
- The limit prompt reuses `viewCommandLine`; do not move it back into a view-replacing modal.

Files in the implementation commit:

```text
internal/tui/content.go
internal/tui/covers_test.go
internal/tui/list_limit.go
internal/tui/list_limit_test.go
internal/tui/mail.go
internal/tui/mail_test.go
internal/tui/modal_test.go
internal/tuikeymap/keymap.go
internal/tuikeymap/keymap_test.go
```

There are no SDK, dependency, CLI surface, README, or generated-file changes in this phase.

### Validation

Completed after the operator-added select-all/mark-seen requirements and final manual acceptance:

```text
go test ./internal/tui ./internal/tuikeymap   # passed
go test ./...                                 # passed
make check                                   # passed
make build                                   # passed
git diff --check                             # passed
```

The successful full gate used:

```bash
PATH="$(go env GOPATH)/bin:$PATH" make check
```

### Next agent

Begin [Phase 5: Complete application remapping, documentation, and hardening](05-complete-remapping-and-docs.md). Preserve the operator's newly added reproduction-led mail reliability and bulk-label requirements. Phase 4 has no known remaining implementation work. Do not modify or stage the unrelated untracked `.pi/` directory.

## Actions

Add:

```text
mail.list.limit          l
mail.list.clear_limit    optional/unbound unless a nonconflicting default is chosen
mail.list.select_all     L
```

`/` continues to invoke the existing server-side HEY search exactly as before.

`L` is currently the default for `mail.navigation.labels`, which is active alongside the mail-list context. Move label navigation to a nonconflicting documented default; do not retain a silent alias or weaken collision validation.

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

## Select-all and mark-seen workflow

When the Imbox has an active local limit:

- `L` selects all currently loaded, reachable messages in the filtered projection with one keypress;
- covered rows and rows hidden by the limit remain unselected;
- existing selections outside the projection are not silently added to this operation;
- the selection count/help should make the result discoverable;
- pressing `e` marks the complete selected set seen, not only the cursor row;
- the backing list, filtered projection, indices, selection, sections, and cover settle correctly after the mutation.

Whether repeated `L` toggles to “select none” or remains idempotent must be made explicit during implementation and pinned with a test. Do not guess by inheriting unrelated single-row Space behavior.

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
- narrow and empty status rendering;
- `L` selects every loaded row in a limited Imbox projection and excludes covered/limit-hidden rows;
- selected `e` marks every selected posting seen;
- the reassigned label-navigation default remains configurable and conflict-free.

## Acceptance criteria

- `l` provides a fast Mutt-like limit over loaded rows.
- The server `/` search is unchanged.
- Filtered indices and actions always target the displayed posting.
- Selection and live updates remain correct.
- A limited Imbox can be selected in one keypress and marked seen as a complete set.
- Scope limitations are visible to the user.
- `make check` passes.

## Commit

Suggested commit title:

```text
Add local limits to TUI mail lists
```
