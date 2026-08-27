# Phase 8: TUI Label Presentation and Workflow

[Previous: Visible message prefetch](07-visible-message-prefetch.md) · [Back to plan](PLAN.md)

## Prerequisite

Phase 7 is complete and stable. Keep the shared posting projection, rendered-row mutation
anchors, configurable-key registry, message cache and foreground/prefetch cancellation
rules intact.

## Objective

Make labels visible where people read mail and make the label-membership workflow feel
like one continuous picker:

- show a thread's labels inline in the Imbox, in the style of HEY's compact label badge;
- show the same labels while reading that thread;
- let the reader press configurable `y` to manage the open thread's labels;
- add a case-insensitive substring filter to the membership picker;
- create a label by typing directly in the picker, then keep the picker open with the new
  label visible and selected.

This phase improves presentation and the existing label membership surface. It does not
add label colors, rename/delete labels, scrape HEY pages, or change label navigation under
`7`.

## Completion and handoff

**Phase 8 is complete, manually accepted, and committed.** The operator accepted compact
labels in Imbox rows and the reader, reader `y` membership, substring filtering, staged
membership across filters, inline creation and post-create selection. Acceptance added one
refinement: Down now enters the filtered choices just like Tab.

Implementation commit:

```text
22243d6 Improve TUI label presentation and workflow
```

The implementation adds a shared bounded badge renderer without changing the two-row list
cost, snapshots posting folders for the reader, keeps reader search/scroll stable across
membership changes, and adds `mail.reader.labels`. The membership picker now separates
the Bubbles-owned `mail.label_filter` context from label-choice actions, so printable
`j`, `k` and spaces remain text while Tab or Down enters the choices. Stages are folder-ID
based and survive filtering.

Inline creation sends HEY's non-idempotent create-and-file request once, then discovers the
new ID from typed navigation. The open picker reconciles in place onto the checked label,
retains unrelated stages and retries discovery without repeating creation. No SDK change
or HTML fallback was needed.

Validation passed with `make check`, `make race-test`, `make build`, smoke-test compilation,
`git diff --check`, and two manual acceptance checkpoints. A live smoke run was not part of
this phase because its development server was unavailable. `.pi/` remains unrelated and
untracked.

## Existing seams and API facts

- `mail.Posting.Folders` already carries the authoritative labels served with ordinary
  posting rows. `mail.NewPosting` sanitizes those names.
- Search matches do not currently carry folders in the typed API. Do not fetch HTML or
  invent memberships to decorate search rows. Render labels wherever the posting payload
  supplies them; the required acceptance path is an ordinary posting-backed Imbox thread.
- `folderPicker` in `internal/tui/folders.go` already handles single and bulk membership,
  mixed state, staged writes, remove-all, scrolling and partial failures.
- `mail.reader` and `mail.list` are disjoint key contexts, so both can default their label
  action to `y` without a conflict.
- HEY's only typed create surface is `Postings().CreateFolder(name, postingIDs...)`. It
  creates a label *while filing the supplied postings*, returns no folder ID, and answers
  no created label body. A successful create therefore must be followed by typed source
  discovery to learn the new ID.

No SDK change should be necessary. If implementation finds that the server's current JSON
no longer matches these facts, update the SDK rather than adding a web-page fallback.

## Product decisions

### Label badges in mail lists

Render labels on the posting's second line, before the sender and excerpt, matching HEY's
placement in the reference screenshot. Use a compact one-line terminal badge styled with
the theme's primary/chrome slots rather than a fixed RGB color. The exact terminal glyphs
may be square or capsule-like, but the name must read as a distinct label rather than part
of the sender.

Keep every posting exactly two rendered rows. Paging, indexed jumps, visible prefetch and
cover geometry all depend on that accounting. For multiple labels:

- preserve HEY's served order;
- show as many complete badges as fit;
- truncate an overlong first badge safely when it is the only one that fits;
- collapse additional labels to a compact `+N` indicator;
- give the sender/excerpt useful remaining space rather than wrapping a third line;
- continue hiding indices, not labels, under the existing narrow-width index threshold.

Use the same row renderer for every ordinary posting source whose payload has folders, not
an Imbox-only fork. This naturally covers Imbox, other boxes, labels and collections while
remaining empty for typed search matches that carry no folder data.

### Labels in the reader

Snapshot the opened posting's folders as reader metadata when a topic opens. Do not derive
topic labels from message bodies or `generated.Topic`: topic JSON has collections but no
folders. Keeping a reader snapshot also prevents a current-source projection mutation
from making the open reader lose its metadata.

Render a compact topic-level label row directly below the subject and before the first
entry. Reuse the same badge helper and width rules as the list. Do not repeat the labels on
every message in a multi-entry thread. Label text should participate in reader search
because it is visible metadata.

A successful add, remove, remove-all or create updates all three applicable local views:

1. the backing posting projection;
2. the open reader's folder snapshot when its posting ID is affected;
3. the still-open membership picker.

Rebuild the reader document without losing its horizontal/vertical viewport position or
its active reader-search query and selected match. Adding the first label must not jump a
reader who is partway through a long thread.

### Configurable reader action

Add a registry action:

```text
mail.reader.labels = ["y"]
```

`y` in `mail.reader` opens the existing membership workflow for
`openThreadPostingID()`. `y` in `mail.list` keeps its current single/selected-row behavior.
The reader help bar, `hey config keys`, README and `docs/tui-keybindings.md` must use the
resolved aliases rather than a literal.

Opening from an ordinary posting-backed source uses the reader's folder snapshot. If no
posting ID is available, show the existing style of inert notice and make no request.
Folder discovery failures retain known folders and use the current retry path.

Add remap, old-default and context-conflict tests. Escape remains hardwired and ordinary
text editing remains owned by Bubbles.

### Filter Labels

Keep one membership picker for list, bulk-list and reader use. Add a visible text field at
the top:

```text
Filter Labels: …
```

The filter applies only to existing label names and is:

- Unicode case-insensitive;
- a literal substring match, not fuzzy matching and not tokenized AND matching;
- recomputed locally without a network request;
- stable in HEY's original label order;
- independent of staged membership, so filtering a staged row out never discards it.

`Create a new label…` and `Remove all labels` are utility rows and remain reachable even
when existing labels are filtered. Show an explicit no-match line when no existing label
matches. Clamp or restore the cursor by choice identity, not by stale numeric index, as the
query changes.

Use two clear focus states so configurable application keys do not steal text:

- the filter field starts focused and sends ordinary editing keys to Bubbles;
- Tab or Down moves to the filtered choices and Shift+Tab returns to the filter;
- while choices are focused, resolved previous/next/stage/save bindings retain their
  existing behavior;
- `/` focuses the filter again from the choices;
- Escape discards the picker as it does today, except that Escape from inline creation
  first cancels only the new-label draft.

Register every application-level focus command in `tuikeymap`; do not add key literals
beside hardwired Escape. Help changes with focus and shows only actions currently usable.

### Inline Create a new label

Do not replace the picker with a separate `Create label` panel. Activating
`Create a new label…` turns that row into a focused Bubbles text input in place. The
filtered choices, staged marks and surrounding picker remain visible.

- Enter with non-blank trimmed text starts creation.
- Blank input stays inline and reports `Enter a label name`.
- Escape restores the utility row without closing the picker or losing staged choices.
- While the request is active, show `Creating…` on that row and prevent duplicate submits.
- A server failure leaves the value inline for correction/retry and does not discard any
  existing stages.

Because create-and-file returns 204 with no ID, use a two-step success lifecycle:

1. call `Postings().CreateFolder` with every target posting ID;
2. refresh typed mail sources and identify the new folder by an ID absent from the
   pre-create folder set, preferring the exact requested name when more than one source
   arrived concurrently.

After reconciliation:

- keep the picker open;
- replace its folder source list without recreating the picker;
- set the filter so the new label is guaranteed visible;
- put the cursor on the new label;
- show it as checked for all target postings, because HEY already filed them during
  creation;
- update the backing postings and open reader snapshot with the real folder ID;
- retain unrelated staged membership changes.

The newly created membership is already committed, not a fake stage. Toggling it afterward
may stage a removal; Enter then saves remaining stages and closes normally.

Give creation/source-refresh messages a request identity and picker identity. A stale
response from an account switch, source switch, closed picker or newer create attempt may
update globally valid source data where appropriate, but must not mutate a newer modal.
If creation succeeds and source refresh fails, say that the label was created but labels
could not be refreshed, retain enough pre-create state to retry discovery, and never send
the non-idempotent create request again.

## Architecture

### Shared badge renderer

Add a small width-aware renderer used by both `contentList.view` and
`buildReaderDocument`. It accepts `[]mail.Folder`, available width and styles, and returns
one sanitized line plus its cell width. Width calculations must use Lip Gloss/runewidth,
not byte counts. It must not alter posting row cost.

Server-provided label names remain untrusted. Existing `mail.NewPosting` values are
sanitized, but picker/source reconciliation can introduce `mail.Source.Name`; sanitize at
the conversion/render boundary as well. Update the terminal sink manifest if the new sink
pattern requires it; do not add an unexplained exemption.

### Picker state

Refactor `folderPicker` around stable choice identities instead of a cursor into a freshly
allocated `choices()` slice. The state should include:

- filter query and filter-input model;
- filter/choices/inline-create focus;
- filtered folder IDs;
- cursor and scroll offset over the current projection;
- existing staged and remove-all state;
- inline create input, status and request generation;
- the target posting IDs and their current membership snapshots.

Expose narrow methods to refresh sources and reconcile a created folder. Do not close and
reopen the modal after source discovery; that would lose filter text, staged choices,
scroll position and focus.

### Mutation and reader consistency

Continue performing network writes in commands and model mutation in `Update`. Reuse
`contentMutationAnchor` when a membership change makes a limited row appear/disappear.
Failures leave the cursor, viewport, picker stages and reader metadata intact.

Source/account switches cancel or stale out picker-specific work using the existing view
context and request identity rules. A live top-page refresh remains authoritative for
posting metadata, but must not overwrite a newer successful local label mutation with a
known older response.

## Tests

### Presentation

- one label appears before sender text in an Imbox row;
- several labels render in served order and collapse to `+N` at bounded width;
- a long/unsafe label is sanitized and truncated by terminal cells;
- a labeled row remains exactly two lines and keeps section/index/date alignment;
- row costs, page movement, jumps, cover geometry and `renderedPostings` are unchanged;
- labels render in other posting-backed sources without name-based Imbox detection;
- no fabricated badge appears when a typed search match has no folders;
- reader labels appear once below the subject for cold, cached and prefetched opens;
- a long reader label is bounded and reader search can match visible label text.

### Reader action and mutation

- default reader `y` opens membership for the open posting;
- list `y` still applies the selected rows;
- remapped reader action works and old `y` stops working after remap;
- list and reader `y` do not conflict because their contexts are disjoint;
- reader add/remove/remove-all updates the reader snapshot and backing row only after
  server success;
- failures preserve reader labels and viewport;
- active search match and reader scroll position survive metadata rebuild;
- help and `hey config keys` report resolved aliases.

### Filter

- matching is case-insensitive literal substring over sanitized display names;
- typing is handled by Bubbles and printable `j`, `k`, spaces and Unicode remain typeable;
- Tab/Down/Shift+Tab and configured focus aliases switch focus correctly;
- stages and mixed membership survive filtering out and back in;
- cursor restoration uses folder identity;
- no-match, utility-row visibility, scrolling and narrow-height behavior;
- bulk targets keep correct mixed/all/none state under a filter;
- Escape discards all stages from the main picker.

### Inline creation

- Create transforms one row inline without replacing picker content;
- blank names, trimming, editing, Escape and duplicate-submit suppression;
- request uses every intended posting ID and realistic label names;
- failure preserves input, filter and stages;
- successful 204 triggers source discovery exactly once, never a second create;
- reconciliation uses a genuinely new folder ID and exact name preference;
- picker stays open, filters to and selects the checked new label;
- backing postings and open reader receive the real ID/name;
- unrelated stages survive creation;
- source-refresh failure supports discovery retry without repeating create;
- stale create/discovery responses cannot mutate a newer picker or account.

Run `make check`, `make race-test`, `make build`, and the applicable smoke-test compilation.
Use deterministic update messages and fake clients; do not sleep waiting for focus or
source refresh.

## Manual acceptance

1. Open an Imbox containing labeled and unlabeled threads. Confirm compact badges appear
   before sender text without adding a third row or disturbing dates and indices.
2. Open a labeled thread, including one that was prefetched. Confirm its labels appear once
   below the subject and the body still opens synchronously.
3. Press `y` in the reader. Add and remove a label, save, and confirm both reader and list
   update after success while Escape returns to the anchored list position.
4. Open the picker again, type fragments containing spaces, `j`, `k` and mixed case, and
   confirm literal substring filtering. Filter a staged row out and back in.
5. Choose `Create a new label…`, type `Project receipts` inline, and submit. Confirm the
   picker remains visible and the new checked label is selected and filter-visible.
6. Stage another label before creating one and confirm that stage remains afterward.
7. Remap `mail.reader.labels`, restart, and confirm the new alias and help work while `y`
   no longer opens labels in the reader.
8. Exercise a narrow terminal, a long label and multiple labels; confirm no wrap, clipped
   date, stale cells or cursor jump.

Pause for manual acceptance after presentation/reader integration and again after the
filter/create lifecycle, because both affect interactive geometry and focus routing.

## Acceptance criteria

- Imbox rows visibly match HEY's label-before-sender hierarchy while remaining two rows.
- The reader displays authoritative posting labels and updates them after successful
  membership changes.
- Configurable reader `y` opens the same safe single-thread membership workflow as list
  `y`.
- Filter Labels performs local case-insensitive substring filtering without losing stages
  or stealing text-editing keys.
- Label creation is inline, non-duplicating and leaves the new checked label selected in
  the still-open picker.
- Account/source staleness, partial failures, terminal safety, mutation anchoring, reader
  viewport stability and background-prefetch rules remain intact.
- Tests, race tests, build and manual acceptance pass.

## Commits

Planning:

```text
4c645d4 Plan TUI label presentation and workflow
```

Implementation:

```text
22243d6 Improve TUI label presentation and workflow
```

Keep this completion/handoff documentation in its own following commit.
