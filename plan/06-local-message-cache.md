# Phase 6: Local Message Cache

[Previous: Complete remapping and hardening](05-complete-remapping-and-docs.md) · [Back to plan](PLAN.md) · [Next: Visible message prefetch](07-visible-message-prefetch.md)

## Prerequisite

Phases 1–5 are committed and stable, including the reported mail reliability fixes. Do not begin cache implementation while the navigation, limit, or bulk-label phases still have uncommitted work.

## Objective

Add a basic local cache for fetched messages so opening the same message body in different mail views does not repeatedly read it from HEY.

A message cached while it is in Imbox must remain reusable after it becomes Previously Seen or moves to Paper Trail. Cache identity therefore follows the account and message, never the box, label, collection, posting, or search view that happened to fetch it.

This is a performance cache, not an offline-mail promise.

## Initial scope

Cache typed message reads and the body-bearing metadata needed by their consumers. The first version should accelerate the shared message fetches used to hydrate/open threads in CLI and TUI paths.

Do not cache:

- credentials, bearer tokens, cookies, or authorization headers;
- rendered terminal output or theme-dependent Markdown;
- list-page cursors as if they were message identity;
- arbitrary failed responses;
- mutable compose/reply drafts without a separate invalidation design.

List-page caching is out of scope unless measurement shows message-body caching cannot provide the requested benefit.

## Identity and reuse

A cache key must include enough account/server identity to prevent data crossing between:

- linked HEY accounts;
- production and development/custom base URLs;
- distinct messages.

Within that boundary, the same message ID is source-independent. Imbox, Previously Seen, Paper Trail, labels, collections, server search, CLI thread hydration, and TUI thread reads should reach the same entry.

Do not key by posting ID or box ID: those change or disappear as a thread moves, while the message does not.

## Expiration

- Default message TTL: **30 days**.
- TTL is configurable in global configuration; repository-local `.hey/config.json` must not control a cache containing private mail.
- Record insertion/fetch time and absolute expiration with each entry.
- Expired entries are misses and are removed opportunistically.
- Successful refresh/replacement resets the entry's expiration.
- Do not serve expired data after a network failure unless a future explicit stale-cache mode is designed.

Choose and document the final config spelling and duration format before implementation. Invalid cache settings must fail cache-aware commands with useful diagnostics without making unrelated configuration unreadable.

## Configurable maximum size and eviction

The cache has a configurable maximum on-disk size.

When space is needed:

1. remove expired entries first;
2. then evict entries with the **least time remaining before expiration**;
3. continue until the new entry fits;
4. if one entry itself exceeds the maximum, return the fetched message normally but do not cache it.

Size accounting must use actual bounded serialized/on-disk bytes rather than message count. Define the default maximum, units/config syntax, and the meaning of zero during implementation and pin them in tests and documentation; the operator specified configurability but not those policy values.

Eviction must be deterministic when expirations tie.

## Storage and safety

- Store under the existing user cache location (`config.CacheDir()`), not the repository and not the credential file.
- Use account/server-separated namespaces and restrictive permissions.
- Bound entry size, aggregate size, decode work, and directory scans.
- Write atomically; a crash must not leave a valid entry replaced by partial data.
- Treat corruption as a cache miss, remove the bad entry, and continue.
- Coordinate concurrent goroutines and CLI processes so readers never observe partial files and eviction cannot race an insert into corruption.
- Cached HEY content remains untrusted. It must still pass through the existing HTML-to-Markdown and terminal-safety boundaries when read.
- Logout/account removal behavior and an explicit cache-clear command need a privacy decision before release. Do not silently claim logout erases mail unless it actually does.

## Architecture

Prefer a small cache package with an interface around message reads rather than cache checks scattered through boxes and views. The network SDK remains the source of truth on misses.

The integration seam must work with both:

- `internal/threadload`, whose `Source` abstraction hydrates CLI thread entries; and
- TUI message/thread loading, which should consume the same account-scoped cached message representation.

Do not bypass the HEY SDK to fill the cache. If the SDK type cannot be serialized/reconstructed safely, define a bounded cache record at the application edge and test conversion in both directions.

Prevent a thundering herd for the same key within one process: concurrent misses for one message should share one fetch where practical.

## Observability and controls

At minimum, provide testable diagnostics for:

- cache location;
- configured TTL and maximum size;
- current size/entry count;
- hit, miss, expired, corrupt, oversized, and eviction behavior.

Decide during implementation whether these belong under an existing config/doctor command or a new cache command. Any new CLI command must update `.surface`, byte-exact help, README examples, and smoke coverage as required by `AGENTS.md`.

Normal output must not become noisy on a cache hit. Verbose/stats output may disclose cache behavior if it remains stable and machine-safe.

## Tests

- default 30-day TTL;
- configured TTL validation and expiration;
- hit avoids a second SDK message read;
- expired entry causes a read and replacement;
- same account/message reused across Imbox, Previously Seen, and Paper Trail views;
- posting/box movement does not change the key;
- linked accounts and base URLs are isolated;
- expired-first eviction;
- least-time-remaining eviction under the size cap;
- deterministic ties;
- oversized single entry is returned but not cached;
- actual byte-size accounting remains under the configured maximum;
- corruption becomes a miss and is cleaned up;
- atomic/concurrent readers and writers;
- bounded entry and scan behavior;
- cached content still passes terminal-safety tests;
- CLI and TUI share cached message bodies;
- logout/cache-clear privacy behavior once decided;
- cache-disabled behavior once the zero-value policy is decided.

Use a fake clock and temporary cache directory. Unit tests must not sleep for TTL behavior or read a real HEY account.

## Acceptance criteria

- Reading a cached, unexpired message avoids another HEY message-body request.
- Cache reuse survives source/view changes for the same account and message.
- Entries expire after 30 days by default.
- The configured maximum is never exceeded after an operation settles, and eviction prioritizes least remaining lifetime after expired entries.
- Account data cannot cross account or base-URL boundaries.
- Corruption and cache-write failures degrade to normal network behavior rather than losing mail access.
- Privacy, configuration, and cache controls are documented.
- `make check`, race tests, and relevant smoke/manual checks pass.

## Completion

Completed on `feature/tui-keybindings-navigation` in:

```text
d09b692 Add a local message cache
```

Final policy decisions:

- Cache root: `config.CacheDir()/messages-v1`.
- Identity: canonical server + positive linked-account ID + message ID, hashed for the
  filename. View/source identity is absent.
- Default TTL: `30d`; configured TTL accepts Go durations and a day suffix, up to `365d`.
- Default maximum: `256MiB`; configured sizes use whole `B`/`KiB`/`MiB`/`GiB` values up
  to `4GiB`.
- `message_cache.max_size: "0"` disables reads and writes without deleting files; a later
  re-enable may reuse entries that have not expired. `hey cache clear` is the deletion
  control.
- Logout removes credentials but retains cached bodies. Shared-machine users are told to
  run `hey cache clear` explicitly.

The implementation stores full typed SDK messages and integrates through one shared
`messagecache.Reader`: `sdkThreadSource` for CLI hydration and `viewContext` for TUI thread
opens. An all-accounts CLI read resolves the topic's positive account ID before looking up
bodies; no `all` namespace exists. Attachment-save reads use the same reader when the SDK
client is account-scoped.

Entries use actual serialized bytes, atomic replacement, restrictive permissions and a
cross-process flock. Reads coalesce per key inside a process. Expiration is removed before
deterministic least-lifetime eviction; corrupt, oversized, scan-limited and storage-error
paths return to the SDK result rather than failing a successful mail read. Cached content
still enters through `mail.NewEntry`/`htmlutil.ToMarkdown` and the terminal-safety model.

`hey cache status`, `hey cache clear`, config show/set, doctor and `--stats` provide the
controls and diagnostics. A smoke test covers status/clear; manual acceptance confirmed a
cold CLI thread read followed by cache hits. `make check`, `make race-test`, `make build`
and smoke-test compilation pass.

## Commit

Implementation commit:

```text
d09b692 Add a local message cache
```

Keep this completion/handoff documentation in its own following commit.
