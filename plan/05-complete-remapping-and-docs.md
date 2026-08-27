# Phase 5: Complete Application Remapping, Documentation, and Hardening

[Previous: Mail-list limit](04-mail-list-limit.md) · [Back to plan](PLAN.md)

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

## Acceptance criteria

- Every application action outside the documented exclusions is configurable.
- No behavior/help drift remains.
- Common list navigation is consistent across Mail, Contacts, and Screener.
- Documentation and CLI tools are sufficient to manage bindings without editing source.
- Full and race gates pass.

## Commit

Suggested commit title:

```text
Complete configurable TUI navigation
```
