# Phase 1: Keybinding Foundation, Configuration, CLI, and Diagnostics

[Back to plan](PLAN.md) · [Next: Reader navigation and search](02-reader-navigation-search.md)

## Objective

Create the global-only keybinding system and migrate the application shell plus all existing mail-list/mail-reader actions to it. This phase adds configuration and remapping, but does not add new reader search, list jump, or list limit semantics.

## Current work to inspect

This phase was partially started before the plan was written. Inspect the working tree for changes in:

- `internal/tuikeymap/keymap.go`
- `internal/config/config.go`
- `internal/cmd/tui.go`
- `internal/cmd/root_test.go`
- `internal/tui/section_view.go`
- `internal/tui/tui.go`
- `internal/tui/mail.go`
- `internal/tui/nav.go`

Complete, simplify, or correct that work. Do not create a parallel keymap package.

## Deliverables

### 1. Action registry

Create a package that does not import `internal/tui`, preferably `internal/tuikeymap`, containing:

- stable action names;
- action descriptions;
- context names;
- default aliases;
- required/optional status;
- key spelling validation;
- override resolution;
- conflict detection;
- resolved-map lookup and display helpers;
- a serializable action catalog for CLI output.

Initial contexts should cover:

```text
global
navigation.section
navigation.subnav
mail.navigation
mail.list
mail.reader
```

Only list actions that work in this phase.

### 2. Conflict model

Validate conflicts across contexts that are active simultaneously. At minimum validate these active sets:

```text
global + navigation.section + mail.navigation
global + navigation.subnav + mail.navigation
global + mail.navigation + mail.list
global + mail.navigation + mail.reader
```

Mutually exclusive contexts may reuse a key. More-specific routing must run before broader global routing.

### 3. Key syntax

Initially support:

- any printable single rune, preserving uppercase;
- `up`, `down`, `left`, `right`;
- `enter`, `tab`, `shift+tab`, `space`;
- `pgup`, `pgdown`, `home`, `end`;
- `backspace`, `delete`, `insert`;
- `ctrl+a` through `ctrl+z` except reserved `ctrl+c`.

Reject:

- `esc`/`escape`;
- `ctrl+c`;
- empty strings;
- unknown names;
- duplicate aliases inside one action;
- same-active-context collisions.

Do not support multi-key sequences or Alt/Meta yet.

Canonicalize Bubble Tea's space representation consistently (`" "` and `space`).

### 4. Config schema

Extend the existing global config:

```json
{
  "tui": {
    "keybindings": {
      "mail.reader.mark_unseen": ["u"],
      "mail.list.reply_later": ["R"]
    }
  }
}
```

Requirements:

- `TUIConfig` is loaded only from the global file.
- Local `.hey/config.json` never affects it.
- Saving keybindings preserves all other known and unknown global keys.
- Empty override maps should omit the `tui` section when practical.
- Arrays replace defaults.
- `[]` unbinds optional actions.
- Reply Later is required, defaults to `R`, and rejects `[]`.
- Ordinary CLI config loading tolerates malformed TUI keybinding structure enough for unrelated commands to run.
- Strict TUI validation happens in TUI startup, key CLI helpers, and doctor.

Add config tests for:

- global loading;
- local config ignored;
- unknown global keys preserved on save;
- valid save/reload;
- malformed TUI config isolated from ordinary config values.

### 5. CLI helpers

Add:

```bash
hey config keys
hey config keys --json
hey config keys defaults
hey config keys validate
hey config keys set <action> <key>...
hey config keys unbind <action>
hey config keys reset <action>
```

Semantics:

- `keys`: list resolved bindings and whether each action is default, overridden, or unbound.
- `defaults`: list built-in actions and defaults.
- `validate`: parse and validate the global TUI section.
- `set`: replace aliases.
- `unbind`: persist `[]`; reject required actions.
- `reset`: remove the override and inherit defaults.

Use existing output helpers and mutation helpers. Provide realistic examples. These are global configuration commands and should not require authentication.

Update:

- README command/config examples;
- `.surface` with `make update-surface`;
- command tests;
- root help literal only if root help changes.

### 6. Doctor integration

Add a `TUI Keybindings` doctor check:

- `ok`: valid defaults or overrides;
- `error`: malformed schema, invalid key, unknown action, required action unbound, or conflict;
- hint: `hey config keys validate`.

Doctor itself must still run when the TUI config is malformed.

### 7. TUI startup and routing

Resolve the keymap in `hey tui` before starting Bubble Tea. Invalid bindings must return a clear error and not enter alternate-screen mode.

Inject the resolved map into `viewContext` or another shared dependency.

Migrate:

- global section jumps;
- focus next/previous;
- account picker opener;
- section/subnav left/right;
- mail box/label/collection navigation shortcuts;
- existing mail-list actions;
- existing mail-reader actions;
- the reader's currently supported line/page/half-page/horizontal scrolling.

Do not yet add top/bottom or search; those belong to Phase 2.

Keep:

- Escape hardwired;
- double Ctrl+C hardwired;
- text form editing owned by Bubbles;
- modal input precedence.

### 8. Dynamic help and headers

- Bottom help must use resolved aliases.
- Show every configured alias, joined consistently, e.g. `j/down`.
- Omit optional unbound actions.
- Section and box headers show the primary alias only.
- A single-character alias that appears in the label may be underlined.
- Multi-character aliases render as a prefix, e.g. `ctrl+m Mail`.
- Behavior and help must come from the same action registry.

### 9. Reply Later migration

Change mail-list Reply Later from lowercase `l` to uppercase `R` in this phase. This reserves lowercase `l` for limit in Phase 4.

Required behavior means the resolved action must always have at least one key, whether inherited (`R`) or explicitly configured.

## Tests

At minimum:

- all defaults resolve without conflicts;
- replacement and unbinding semantics;
- required action cannot be unbound;
- unknown action errors;
- invalid/reserved key errors;
- same-active-context conflict errors;
- mutually exclusive reuse succeeds;
- config global/local behavior;
- CLI helper read/write/reset/validate behavior;
- doctor valid and invalid states;
- remapped action triggers behavior and old default no longer does;
- help shows every alias;
- header shows primary alias;
- Escape/Ctrl+C remain hardwired;
- forms continue to receive printable keys.

## Acceptance criteria

- A user can remap `mail.reader.mark_unseen` from `u` to another key and both behavior and help change.
- `mail.list.reply_later` defaults to `R`.
- Invalid TUI bindings block only TUI/key diagnostics, not ordinary CLI commands.
- The CLI can list, set, unbind, reset, and validate working actions.
- `hey doctor` reports keybinding validity.
- `make check` passes.

## Commit

Suggested commit title:

```text
Add configurable TUI keybindings
```
