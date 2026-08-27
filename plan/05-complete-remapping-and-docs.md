# Phase 5: Complete Application Remapping, Documentation, and Hardening

[Previous: Mail-list limit](04-mail-list-limit.md) · [Back to plan](PLAN.md) · [Next: Local message cache](06-local-message-cache.md)

## Prerequisite

Phases 1–4 are committed and stable.

## Objective

Complete the promise that every application action outside text editing is configurable, extend common list navigation to Contacts and Screener, and finish user-facing documentation and diagnostics.

## Context migration

Add named actions and contextual routing for remaining application behaviors in:

- contacts list and detail;
- Screener pending/history lists and decisions;
- calendar navigation and recording actions;
- journal navigation;
- account picker;
- move picker;
- label navigation/membership picker;
- collection navigation/membership picker;
- cover picker;
- attachment panel;
- compose/reply/forward form application commands such as submit/cancel/focus changes, while leaving text editing itself to Bubbles;
- habit and time-track category forms;
- any remaining literal application shortcuts found by repository search.

Do not make Ctrl+C or Escape configurable. Escape semantics remain hardwired for closing/canceling the active layer.

## Shared list vocabulary

Apply the Phase 3 navigation vocabulary to Contacts and Screener where meaningful:

```text
j/down
k/up
g
G
pgdown
pgup
ctrl+d
ctrl+u
```

Visible indices may be added where useful, but do not force mail-specific semantics onto calendar or journal grids.

## Modal and form design

### Pickers

Picker selection/navigation actions are configurable in their own contexts. Help comes from the resolved aliases.

### Text forms

Application commands may be configurable:

- submit;
- cancel remains hardwired Escape;
- next/previous field if this can be separated safely from text input.

Printable text, cursor movement, deletion, word operations, and platform text-editing keys remain Bubbles behavior.

Input precedence from the main plan remains mandatory.

## Catalog and validation completeness

- `hey config keys defaults` lists every working application action in this build.
- No listed action is a stub.
- Every literal shortcut remaining in TUI production code is either:
  - hardwired Escape/Ctrl+C;
  - text-input behavior;
  - documented as intentionally not configurable;
  - or migrated to the registry.

Consider a test/static manifest analogous to the terminal sink manifest that inventories allowed literal key handling. This can prevent future actions from bypassing the keymap.

## Documentation

Update README with:

- global config path;
- JSON schema;
- replacement/unbinding/reset semantics;
- required Reply Later behavior;
- context reuse and conflict rules;
- hardwired Escape/Ctrl+C;
- text editing exclusion;
- CLI helper examples;
- less-like reader defaults;
- Mutt-like list and limit defaults;
- local-limit loaded-row scope;
- server `/` search distinction.

Add a focused document if README becomes too large, for example:

```text
docs/tui-keybindings.md
```

Link it from README.

Document representative config:

```json
{
  "tui": {
    "keybindings": {
      "mail.reader.mark_unseen": ["U"],
      "mail.reader.half_page_up": ["u", "ctrl+u"],
      "mail.list.reply_later": ["R"],
      "mail.list.jump": [";"],
      "mail.list.limit": ["l"]
    }
  }
}
```

## Doctor and CLI polish

- Doctor reports TUI binding validity consistently.
- `hey config keys` output is stable, sanitized, and useful in styled/JSON modes.
- Mutation summaries follow repository conventions.
- Unknown and unsupported actions include useful hints.
- Config rewrite preserves unknown keys.
- Invalid keybindings never break unrelated commands.

## Compatibility and upgrade behavior

- Existing users with no `tui` section get documented defaults.
- New defaults that changed from prior versions are called out: Reply Later `R`, list `j/k`, `g/G`, and `l` limit.
- Removed old defaults do not continue as hidden aliases unless explicitly intended.
- New versions may add actions without requiring config migration.
- Unknown actions remain errors by product decision; error messages should identify the exact action and suggest `hey config keys defaults`.

## Reported mail reliability and bulk-label bugs

Treat these as reproduction-led bug work. They may be pre-existing and must not be attributed to the navigation phases without evidence.

### Missing-resource thread open must be recoverable

Reproduce opening the LinkedIn Imbox message titled “I want to connect,” which was reported to show a red ASCII `resource not found` box and leave the TUI apparently frozen until double Ctrl+C.

- Inspect the posting identity and route before assuming it is an ordinary topic; bundles and postings with no topic ID need a deliberate nonfatal path.
- A 404 or other failed detail read must return control to the existing list and leave navigation, retry, and quit usable.
- Show a bounded, sanitized notice instead of promoting a single thread-open failure to an application-fatal error view.
- Add a regression test for the actual reproduced response shape, plus a generic failed-detail recovery test.

### Replies must not copy the acting user

Reproduce the report that a reply is sent to the intended correspondent and to the acting user.

- Do not locally guess the current user's aliases, catch-alls, or redelivery contacts.
- HEY's reply context endpoint (`GET /entries/{id}/replies/new.json`) owns those exclusion rules. `hey-sdk/go` v0.28.0 exposes it as `Entries().NewReply`; use that typed operation for both CLI and TUI recipient construction.
- Preserve the rule that the answered entry's sender is moved onto To.
- Cover To/CC/BCC and acting-user alias exclusion in tests.
- Pin a released SDK operation rather than leaving a temporary local `replace` directive.

### Bulk label membership must be complete and staged

Reproduce applying a label with `y` after selecting several Imbox rows; the report is that only one or two rows receive it.

- The operation must use the complete selected-ID set and must not silently degrade to the cursor posting.
- Space stages/toggles label choices without writing.
- Enter accepts and saves every staged change.
- Escape discards staged changes and performs no writes.
- Applying a staged label-add applies it to every selected thread. Define and test mixed-membership and removal semantics before implementation.
- Bound concurrency, retain successful updates, and report partial failures with enough information to retry safely.
- Keep single-posting label behavior consistent with the same staged picker model.

## Testing and audit

- repository-wide search for literal key comparisons;
- routing tests in every migrated context;
- help reflects all aliases;
- header primary aliases;
- conflict tests for each overlapping context family;
- forms still accept ordinary typing;
- Escape and Ctrl+C hardwired tests;
- config CLI snapshots/surface;
- doctor diagnostics;
- README examples;
- narrow terminal rendering;
- race-sensitive live update/jump/filter tests.

Run:

```bash
make check
make race-test
make build
```

If smoke infrastructure is available, run relevant TUI/manual checks but do not make unavailable live services a blocker for unit-complete work.

## Manual acceptance script

In Ghostty:

1. Launch `./bin/hey tui` with defaults.
2. Navigate lists with `j/k`, arrows, pages, `g/G`.
3. Jump with `;` across more than one loaded page.
4. Cancel a jump and observe held-update status.
5. Limit with `l`, cycle fields, open a thread, return, and clear the limit.
6. Search a long message with `/`, then use `n/N` and observe status/highlights.
7. Remap representative keys with `hey config keys set`.
8. Restart and verify routing, help, and headers all update.
9. Introduce a conflict and verify TUI refuses to start, doctor reports it, and `hey box` still runs.
10. Reset overrides and verify defaults return.
11. Open a known missing/non-topic posting and verify a failed detail read returns to a usable list.
12. Reply to an inbound message and verify the acting user and their aliases are excluded.
13. Select several Imbox rows, stage a label with Space, cancel once with Escape, then commit with Enter and verify every row is updated.

## Acceptance criteria

- Every application action outside the documented exclusions is configurable.
- No behavior/help drift remains.
- Common list navigation is consistent across Mail, Contacts, and Screener.
- Documentation and CLI tools are sufficient to manage bindings without editing source.
- Full and race gates pass.

## Completion

Completed on `feature/tui-keybindings-navigation`.

The work is grouped across the configurable-keybindings, reader, and indexed-mailbox
commits. Bundle and bulk actions live with indexed mailbox navigation; authoritative reply
context lives with the reader improvements.

The final implementation:

- routes every full-screen TUI application action through `internal/tuikeymap`, including
  Contacts, Screener, Calendar, Journal, account/picker/form contexts and viewport
  navigation;
- keeps Escape/Ctrl+C and multiline Enter behavior hardwired, with a source audit preventing
  new literal application keys;
- lists resolved action contexts in `hey config keys`, rejects terminal controls and bidi
  controls in configured key names, preserves unrelated config keys and reports invalid
  maps through `hey doctor` without breaking unrelated commands;
- resolves bundle postings through `app_bundle_url`, keeps failed detail reads recoverable,
  stages bulk label changes over the complete selected-ID set, and moves every selected
  Imbox posting to Paper Trail;
- uses the typed `Entries().NewReply` operation from `hey-sdk/go` v0.28.0 for both CLI and
  TUI recipients, preserving HEY's acting-user and alias exclusions without a local SDK
  checkout;
- documents configuration, context conflicts, less/Mutt defaults and local-limit scope in
  `docs/tui-keybindings.md`.

Manual acceptance covered bundle/thread recovery, bulk Paper Trail, reply exclusions,
Contacts/Screener navigation and representative Calendar remapping. `make check`,
`make race-test`, and `make build` pass.

Phase 6 may now begin from committed, stable navigation and reliability behavior.

## Commit structure

The configurable-keybindings commit contains the shared registry and remaps for the
application's existing views. Feature-specific bindings remain beside the reader, indexed
mailbox, limit, and label implementations that use them.
