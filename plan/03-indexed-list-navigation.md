# Phase 3: Indexed Mail-list Navigation and Bounded Jumps

[Previous: Reader navigation](02-reader-navigation-search.md) · [Back to plan](PLAN.md) · [Next: Mail-list limit](04-mail-list-limit.md)

## Prerequisite

Phases 1 and 2 are committed. The action registry, dynamic help, and shared status-line mechanism exist.

## Objective

Give every mail list a Mutt-like indexed navigation model with visible row numbers, standard movement, loaded-top/bottom commands, paging, and a bounded jump prompt that understands cursor pagination.

## Completion and handoff

**Phase 3 is complete, manually accepted, and committed.** The operator tested indexed navigation and bounded jumps in the TUI and reported that the final result looks good. During the checkpoint, the jump input was moved from a view-replacing modal to a Mutt/Vim-style command line at the bottom of the unchanged list, and list geometry was corrected so paging into a newly fetched page cannot leave the cursor below the visible screen.

Implementation commit:

```text
74f738b Add indexed navigation to TUI mail lists
```

The commit is on `feature/tui-keybindings-navigation` after the Phase 2 handoff commit `e508d21`.

### What landed

- Configurable Mutt-like list actions for row, page, half-page, top, loaded-bottom, jump, and open navigation across boxes, labels, collections, and server-search results.
- One-based visible indices with a projection-oriented `contentList` API, cover-aware numbering, growing column width, and automatic hiding below 48 columns.
- A stable `current/visible-total` list status, including page loading, bounded-jump progress/outcomes, and deferred-live-update state.
- Rendered-row-aware full- and half-page movement that accounts for section headings and two-row postings.
- `G` movement to the loaded bottom with exactly one page adopted or requested per press, preserving the old bottom posting when that page arrives.
- A positive-decimal `;` jump command line. It lands on loaded rows immediately, sequentially reads up to ten cursor or numbered search pages, detects true end, can resume after the cap, and cancels active requests on hardwired Escape.
- Separate page-request reasons and cancellation handles so automatic growth, `G`, and jump responses cannot chain or settle as one another. Stale canceled responses are rejected by request ID.
- Live top-page refresh deferral during the prompt and active fetch, with `updates waiting` shown and the existing retry path retained.
- Root `viewCommandLine` support that renders input in the bottommost row while reserving the prior help geometry, so opening the prompt neither clears nor moves the list under the reader's eyes.
- List-header row reservation and cursor reclamping on geometry changes, preventing notices or the Screener invitation from pushing a selected or newly fetched posting under the footer.
- Label and collection membership defaults moved from conflicting `g`/`k` to configurable `y`/`Y`; retry notices now use resolved aliases.

### Design context to preserve

- `contentList.cursor` and list actions now speak in visible positions through `visibleCount`, `visiblePosting`, `rawIndexForVisible`, `visiblePositionForRaw`, and `moveToVisible`. The Phase 3 projection is identity except for covered rows; Phase 4 should add filtering at this seam rather than putting indices or cursor logic back onto raw `postings` offsets.
- Raw mutations still identify backing postings by ID/index. Preserve selection and cursor by posting ID when a refresh, mutation, cover, or future filter changes the projection.
- Full- and half-page navigation share the row accounting used by rendering (`rowCostAt`, section headings, and two-row postings). Do not replace it with a fixed posting count.
- `G` and bounded jumps reuse the existing page-below lanes but tag ownership with `moreRequestReason`. `G` adopts an automatic request already in flight and changes its reason so it cannot chain. Jumps add cancellable contexts and request-ID invalidation without merging into top-page or live-refresh lanes.
- Cursor box pagination and numbered server-search pagination remain distinct behind the small jump helpers. Search continues to own `searchNextPage`; ordinary sources continue to own opaque `listPaging` cursors.
- `viewCommandLine` is distinct from `viewStatus`: command input replaces the rendered help at the absolute bottom while keeping its rows reserved; ordinary list and reader state remains a one-line status. Phase 4's Mutt-style local-limit prompt should reuse this command-line behavior rather than introduce another view-clearing modal.
- `listScreenView` subtracts standing notice/Screener header rows from the active list. `contentList.setSize` reclamps the cursor whenever geometry changes. Keep both when adding filtered-list status or notices.
- The minimum indexed width is the tested `indexedListMinWidth = 48`. Narrow lists intentionally retain status counts while spending row width on message metadata.

Files in the implementation commit:

```text
internal/tui/collections_test.go
internal/tui/content.go
internal/tui/indexed_navigation_test.go
internal/tui/keymap_test.go
internal/tui/list_jump.go
internal/tui/list_jump_test.go
internal/tui/mail.go
internal/tui/mail_test.go
internal/tui/modal_test.go
internal/tui/section_view.go
internal/tui/tui.go
internal/tui/tui_test.go
internal/tuikeymap/keymap.go
internal/tuikeymap/keymap_test.go
```

There are no SDK, dependency, CLI surface, README, or generated-file changes in this phase.

### Validation

Completed after the operator's prompt-placement and fetched-row visibility fixes, plus the final in-flight `G` adoption regression tests:

```text
go test ./internal/tui ./internal/tuikeymap   # passed
make check                                   # passed
make build                                   # passed
git diff --check                             # passed
```

The successful full gate used:

```bash
PATH="$(go env GOPATH)/bin:$PATH" make check
```

### Next agent

Begin [Phase 4: Mutt-like local limit/filter](04-mail-list-limit.md). Phase 3 has no known remaining implementation work. Reuse the visible-projection and bottom command-line seams described above. Do not modify or stage the unrelated untracked `.pi/` directory.

## Scope

Apply to:

- HEY boxes;
- labels;
- collections;
- server-search result lists.

Contacts and Screener are Phase 5.

## Actions and final defaults

Add or finalize:

```text
mail.list.next                 j, down
mail.list.previous             k, up
mail.list.page_down            pgdown
mail.list.page_up              pgup
mail.list.half_page_down       ctrl+d
mail.list.half_page_up         ctrl+u
mail.list.goto_top             g
mail.list.goto_loaded_bottom   G
mail.list.jump                 ;
mail.list.open                 enter
```

These are configurable.

Resolve collisions from the old list vocabulary:

- Reply Later is already `R` from Phase 1.
- `g` is no longer the label-membership default.
- `k` is no longer the collection-membership default.
- Assign nonconflicting documented defaults to label and collection membership, or leave optional actions unbound if the operator approves during checkpoint testing. Do not retain silent conflicts.

## Visible indices

Render one-based visible indices in each row:

```text
  1  Alice     Quarterly planning
  2  Amazon    Return confirmed
```

Requirements:

- index is position in the visible projection;
- exclude covered rows;
- after Phase 4, index is position in the filtered projection;
- index column width grows with the visible count;
- preserve row alignment and terminal safety;
- automatically hide the index column below a tested minimum width;
- status still shows `current/visible-total` when indices are hidden;
- section headings do not consume indices.

## Cursor and page movement

### `g`

Move to the first reachable visible row.

### `G`

- Move to the bottom of currently loaded reachable rows.
- If another page exists, trigger exactly one page-below request.
- Keep the cursor on the old loaded-bottom posting when that page arrives.
- A second `G` moves to the newly loaded bottom and may request one more page.

### Page movement

Preserve the selected row's relative screen position where possible. Movement must understand variable row cost from section headers and the two-line posting rows.

Avoid implementing page movement as a guessed fixed posting count. Use rendered row accounting already available in `contentList`.

## Jump prompt

### Interaction

- `;` opens jump-to-index.
- v1 requires Enter to submit. This is deterministic and avoids timeout/prefix ambiguity with unknown totals.
- Input accepts positive decimal integers only.
- Escape is hardwired and cancels both prompt and active jump fetch.
- Prompt is an application modal, not a general text-editor remapping surface.

### Lazy pagination

A target may exceed loaded rows. Fetch sequential pages until:

1. target becomes available;
2. true end is reached;
3. ten additional pages have been fetched;
4. user cancels;
5. a request fails.

Use the existing page-below request lane or a clearly separate jump lane. Never confuse jump responses with top-page reads or live refreshes.

Outcomes:

- Target available: land on `target - 1` in visible index terms.
- True end before target: land on last row and show `End of list · N messages`.
- Ten-page cap before target: land on last loaded row and show `Jump stopped after loading 10 pages · N/target`; repeating the jump continues.
- Request error: keep the safest known cursor and show an error without losing loaded data.

### Live refresh hold

While the prompt or jump fetch is active:

- hold application of live top-page refreshes;
- do not drop the fact that refresh is due;
- status displays `updates waiting`;
- apply/retry after jump completion or cancellation.

The existing live-refresh deferral around forms and mutations is the pattern to extend.

## Status line

Examples:

```text
23/87
87/87 · loading more…
330/500 · loading jump… · updates waiting
330/500 · jump stopped after 10 pages
```

`visible-total` means loaded and reachable, not server total unless true end is known.

## Data-model preparation for filtering

Do not bake indices directly into raw `postings` assumptions. Phase 4 will add a filtered projection. Prefer list APIs such as:

```text
visibleCount
visiblePosting(position)
rawIndexForVisible(position)
moveToVisible(position)
```

The cursor should be defined in visible-position terms, while mutations that update the backing posting can translate to raw indices/IDs.

Preserve selections by posting ID.

## Tests

- indices on ordinary lists;
- indices exclude covered rows;
- indices hide at narrow widths;
- status fallback at narrow widths;
- `j`/`k` and arrow aliases;
- first/loaded-bottom behavior;
- one-page-only `G` loading;
- cursor remains on old bottom after append;
- relative page movement with section headings;
- jump to loaded row;
- jump fetching multiple cursor pages;
- true end before target;
- ten-page cap;
- repeat after cap;
- Escape cancellation and stale response rejection;
- jump request failure;
- live refresh held and resumed;
- search-result numbered pages work alongside box cursor pages;
- labels/collections/boxes all work;
- dynamic help and remapping.

## Acceptance criteria

- A reader can navigate every mail list with Mutt-like keys.
- Visible indices remain truthful under covers and lazy loading.
- Jumps are bounded, cancelable, and cursor-safe.
- Live updates are delayed rather than lost.
- `make check` passes.

## Commit

Suggested commit title:

```text
Add indexed navigation to TUI mail lists
```
