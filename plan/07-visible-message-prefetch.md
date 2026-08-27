# Phase 7: Visible Message Prefetch

[Previous: Local message cache](06-local-message-cache.md) · [Next: TUI labels](08-tui-labels.md) · [Back to plan](PLAN.md)

## Prerequisite

Phase 6 is committed and stable. The typed message cache is the only destination for
prefetched bodies; do not add a second TUI-only cache or bypass `messagecache.Reader`.

## Objective

While a mail list is on screen, populate the local message cache in the background for
the threads whose rows are actually rendered. Opening a settled, fully warmed thread
should reuse both its in-memory topic summary and its on-disk message bodies rather than
waiting for the same reads in the foreground.

This is bounded speculative work, not mailbox synchronization and not offline mail.

## Completion and handoff

**Phase 7 is complete, manually accepted, and committed.** The operator exercised cold and
warm list reads, immediate prefetched thread opening, navigation cancellation, status
feedback, covered Imbox behavior, local-limit filing, unread returns and bulk seen
anchoring.

Implementation commits:

```text
ce078e3 Prefetch visible TUI messages
90cce47 Stabilize TUI mail transitions and mutations
```

The follow-up commit includes the reproduction-led hardening found during acceptance:
fully hydrated warm threads open without the foreground loading screen; inline images load
after the body; active prefetch alone appears in the status bar; the covered Imbox finds
its fold with bounded read-ahead, keeps stable art geometry and peeks at Previously Seen;
reader/list transitions clear stale terminal cells; `a` sets an open thread aside; and
thread returns plus local mutations preserve an adjacent rendered-row anchor. Filtered
Paper Trail filing updates the loaded Imbox locally instead of replacing it with one page.

`make check`, `make race-test`, `make build`, targeted smoke-test compilation and manual
acceptance pass. `.pi/` remains unrelated and untracked.

## Product decisions

### Policy

Add a global-only setting:

```json
{
  "message_cache": {
    "ttl": "30d",
    "max_size": "256MiB",
    "prefetch": "visible"
  }
}
```

Accepted values:

- `visible` (default): prefetch the bounded first page of each rendered thread.
- `off`: keep on-demand caching only. A TUI thread open, body-bearing `hey threads`, or
  `hey attachments` read can still populate the cache.

`message_cache.max_size: "0"` continues to disable the cache entirely and therefore
also disables prefetch. Repository-local `.hey/config.json` must never control this
behavior.

### What is visible

Use the same projection and row accounting that `contentList.view` uses:

- include only rows that fit from `scrollOff` in the rendered list height;
- honor local limits;
- exclude Imbox Previously Seen rows while the cover hides them;
- include Previously Seen after the cover is lifted or disabled;
- work for every ordinary mail source (Imbox, Feed, Paper Trail, Reply Later, Set Aside,
  Bubble Up, labels and collections) and server-search results;
- do not prefetch rows merely because their page has been loaded below the viewport;
- do not prefetch the list behind a modal, thread reader, account picker, another section,
  or The Screener.

A posting without a topic ID is skipped. Bundle postings use the topic ID already resolved
from `app_bundle_url`.

### What is fetched

A posting names a topic but not all of its entries. For each target:

1. Read `Topics().Get` for the first-page entry summaries and authoritative account ID.
2. Admit at most the first ten entry IDs.
3. Read each admitted message through the existing account/server-bound
   `messagecache.Reader`.
4. Never fetch images or attachment blobs and never mark the posting seen.

The complete admitted first page is preferred over latest-message-only prefetch: the
current foreground reader waits for every first-page message, so warming only one would
not make a multi-message thread ready to open.

## In-memory warm topics

Keep a bounded session-only hot map of prefetched `generated.Topic` values and their
already safety-converted `mail.Entry` values. `messagecache.Reader` remains the only
durable body cache; the hot representation exists so a completed thread can render
synchronously rather than showing a loading frame while reading its cached bodies back
from disk. Inline images are deliberately absent and load after the body is visible.

Add account ID and updated-at to `mail.Posting`. A warm-topic fingerprint includes:

- topic ID;
- account ID when the posting supplies it;
- posting updated-at;
- visible-entry count.

Search rows use the topic account ID and updated-at they already carry. A changed live
posting invalidates the old fingerprint. Bound the warm-topic map to 64 entries with
deterministic least-recently-used eviction. Nothing is persisted: a new TUI session may
read visible topic summaries again, while the much larger message bodies remain reusable
on disk.

## Scheduling and budgets

Background work must always yield to foreground interaction.

- Debounce visible-range changes for 250 ms.
- Prioritize the cursor row, then the remaining rendered rows from top to bottom.
- Admit at most three new topics in one batch.
- Run at most two topic requests and four message requests concurrently.
- Admit at most ten entries per topic.
- Across one account/view generation, attempt at most 100 topics and 200 background
  message misses, and retain at most 64 MiB of fetched message content. Cache hits do not spend the request
  budget. The response transport's existing 16 MiB cap remains the per-request ceiling.
- Do not retry a failed background operation beyond the SDK's own retry policy. Give a
  failed fingerprint a five-minute cooldown; a changed posting may try immediately.
- Continue with another small batch only if the viewport generation is still current and
  Mail is still an uncovered list on screen.

Cache hits are discovered by calling `messagecache.Reader.Message` with the SDK fetch as
its miss closure; do not add an unlocked file-presence check.

## Cancellation and foreground priority

Give prefetch its own context and generation, separate from top-page, page-below, live and
foreground-detail request lanes.

Cancel queued/in-flight prefetch when:

- the visible range or source changes;
- the active account changes;
- the user opens a thread or form;
- search starts or closes;
- Mail stops being the active section;
- the TUI exits.

Canceled results must never update warm-topic state for a newer generation. Cache entries
that completed atomically before cancellation remain valid. Foreground thread opening does
not wait for prefetch: it cancels speculative work, adopts a matching completed warm topic
when present, and otherwise follows the current read path.

## Bubble Tea architecture

Keep model mutation on the update loop:

- a debounced message carries the visible-target generation;
- a command reads one bounded batch and returns per-topic results;
- the update handler validates the generation, updates warm/cooldown/budget state, and
  schedules the next batch if appropriate;
- errors stay silent because this is optional optimization, not a failed user request.

Use a small source interface around topic and message reads so unit tests do not require a
real HEY server. Do not show the foreground spinner or failure notices for prefetch. The
mail-list status may say `prefetching…` only while a batch is active, never for the debounce
or an already-warm target check.

The top-level model must tell `mailView` whether Mail is actually visible. Keeping a
section alive for state preservation is not permission to continue network work behind
Calendar, Journal, Contacts, an account picker or The Screener.

## Observability

Extend cache/TUI diagnostics with process-local prefetch counters suitable for tests:

- batches started/completed/canceled;
- topics attempted/warmed/failed;
- message hits/misses/failed;
- request- or byte-budget exhaustion.

Normal TUI output keeps optional failures quiet and shows only transient active work.
`hey cache status` continues to report durable entry count and bytes; no persistent
analytics file is added.

## Tests

- `prefetch` defaults to `visible`, accepts `off`, rejects everything else, and is
  global-only;
- `off` preserves on-demand caching;
- max size zero suppresses prefetch;
- rendered-range extraction follows two-line rows and section headings;
- covered, limited and loaded-but-offscreen rows are excluded;
- Previously Seen is admitted when the cover is lifted;
- cursor-first priority;
- boxes, labels, collections and search results use the same scheduler;
- bundle topic IDs work and topic-less rows are skipped;
- topic, entry, batch, concurrency, request and byte limits;
- rapid navigation debounces and stale generations are rejected;
- account/source/section/modal/thread switches cancel work;
- foreground open is not blocked and reuses a matching warm topic;
- changed updated-at/entry-count invalidates warm state;
- failed background reads are silent and cool down;
- prefetch never marks seen, fetches images or downloads attachments;
- cache hits spend no background miss budget;
- messages cached by prefetch are shared with CLI hydration;
- cached untrusted HTML still enters through the existing terminal-safety path;
- race test covers cancellation, cache clear and concurrent foreground/prefetch reads.

Use fake clocks and explicit completion channels. Do not sleep for debounce, cooldown or
budget tests.

## Manual acceptance

1. Clear the cache and launch the TUI.
2. Leave an Imbox or Feed list still until the debounce and bounded batch complete.
3. Open the cursor thread and confirm it opens from warm topic/message data.
4. Scroll to a new set of rows and confirm only those rows are fetched.
5. Confirm covered Previously Seen rows are untouched, then lift the cover and confirm they
   become eligible.
6. Set `message_cache.prefetch` to `off`, restart, and confirm list idling performs no topic
   or message prefetch while opening a thread still caches on demand.
7. Switch accounts and sections during prefetch and confirm no stale result or foreground
   delay.

## Acceptance criteria

- A settled visible thread can open without repeated topic/body requests once fully warm.
- Hidden and offscreen rows do not cause speculative reads.
- Background work is bounded, cancelable, silent and lower priority than foreground work.
- Account/server isolation and terminal safety remain intact.
- `off` means on-demand caching, while max size zero means no cache.
- `make check`, race tests and manual acceptance pass.

## Commits

Implementation:

```text
ce078e3 Prefetch visible TUI messages
90cce47 Stabilize TUI mail transitions and mutations
```

Keep this completion/handoff documentation in its own following commit.
