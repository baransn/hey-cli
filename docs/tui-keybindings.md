# TUI keybindings

The TUI's application commands are configurable. The resolved keymap drives input,
headers, and bottom-bar help together.

## Configuration

Overrides live only in the global configuration file:

```text
~/.config/hey-cli/config.json
```

A repository's `.hey/config.json` cannot change TUI keys because bindings can invoke
mutations. The JSON shape is:

```json
{
  "tui": {
    "keybindings": {
      "mail.reader.set_aside": ["a"],
      "mail.reader.labels": ["y"],
      "mail.reader.mark_unseen": ["U"],
      "mail.reader.half_page_up": ["u", "ctrl+u"],
      "mail.list.reply_later": ["R"],
      "mail.list.jump": [";"],
      "mail.list.limit": ["l"]
    }
  }
}
```

Each entry **replaces** that action's complete default alias list. It does not add to
the defaults. Use the CLI rather than editing JSON when possible:

```bash
hey config keys                         # resolved keys, context, and status
hey config keys defaults                # every action in this build
hey config keys set mail.reader.mark_unseen U
hey config keys set mail.reader.line_down down j
hey config keys unbind mail.list.reload
hey config keys reset mail.reader.mark_unseen
hey config keys validate
```

`unbind` stores an empty list. It is allowed for optional actions. Reply Later
(`mail.list.reply_later`, default `R`) is required and cannot be unbound. `reset` removes
the override, so defaults added by a future version become available without a config
migration.

Unknown actions are errors. Run `hey config keys defaults` to find the exact action name
supported by the installed build. Invalid TUI bindings prevent `hey tui` from starting
and are reported by `hey doctor`, but do not prevent unrelated CLI commands from running.
Configuration rewrites preserve unrelated JSON keys.

## Keys and conflicts

Single printable keys retain their case. Named keys include `up`, `down`, `left`,
`right`, `enter`, `tab`, `shift+tab`, `space`, `pgup`, `pgdown`, `home`, `end`,
`backspace`, `delete`, and `insert`. Control chords use names such as `ctrl+d`.

Aliases must be unique within one context and across contexts active at the same time.
The same key may be reused in mutually exclusive contexts. For example, `j` can mean the
next row in `mail.list` and line down in `mail.reader`; those views cannot receive a key
at the same time. `hey config keys set` and `validate` reject a real collision before it
can be saved.

The first alias is the primary one shown in compact headers and action-specific notices.
Help shows every resolved alias for the actions it presents.

Escape and Ctrl+C are intentionally not configurable:

- Escape cancels or closes the active form, picker, prompt, or detail layer.
- Ctrl+C twice quits the TUI.

Text editing remains owned by the Bubbles input widgets. Printable text, cursor movement,
deletion, word editing, and Enter inside a multiline body are not application actions.
Application-level form commands such as next field and submit are configurable in their
form contexts.

The small yes/no confirmation used by interactive CLI setup and sign-in is separate from
the full-screen TUI. Its `y`/`n`, arrows, Enter, Escape, and Ctrl+C behavior is fixed.

## Default navigation

The Mail header follows HEY's numbered destinations: `1` Imbox, `2` The Feed, `3` Paper
Trail, `4` Reply Later, `5` Set Aside, `6` Bubble Up, `7` Labels, `8` Sent, and `9`
Previously Seen. Sent is a read-only topic view: open, reply, forward, search and local
navigation remain available there, while posting actions such as move, label, seen, trash
and spam do not.

The message reader follows less-like defaults:

- `j`/`down` and `k`/`up`: one line
- `space`/`f`/`pgdown` and `b`/`pgup`: one page
- `d`/`ctrl+d` and `u`/`ctrl+u`: half a page
- `g` and `G`: top and bottom
- `/`, then `n`/`N`: search within the loaded thread
- `h`/`left` and `l`/`right`: horizontal movement when needed
- `I`: show the current message's thread ID and cache state in the status bar
- `y`: manage labels for the open thread
- `a`, `p`, and `u`: move the open thread to Set Aside, move it to Paper Trail, or return
  it to the Imbox as unseen

Mail, Contacts, and Screener lists use Mutt/Vim-like navigation where meaningful:

- `j`/`down` and `k`/`up`: next and previous row
- `pgdown`/`pgup`: one rendered page
- `ctrl+d`/`ctrl+u`: half a rendered page
- `g`: first loaded row
- `G`: last loaded row; at the loaded end, another press reads at most one more page
- `I`: show the selected thread's latest message ID and cache state

In a mail list, `;` jumps to a one-based visible index. A jump may fetch more rows but is
bounded to ten pages per attempt. Repeating the jump resumes it. While the prompt is open,
Tab switches to direct thread-ID navigation. A message's thread ID is
`<topic-id>-<entry-id>`; for example, `;`, Tab, `12345-6`, Enter opens thread `12345` at
message `6` without walking the current list.

On an Imbox, Feed, Set Aside, Reply Later, Paper Trail, Sent, label, collection, or search
row, `I` reports the thread's latest message as
`Thread ID: 12345-6 · Cached: yes|no`. If the visible prefetch has not already supplied the latest entry ID, this reads only the topic
summary; it never fetches the message body. In an open thread, `I` reports the message at
the top of the viewport in the same form. The ordinary position/search status returns on
the next command.

## Local limits and server search

`l` opens a Mutt-like **local limit**. It immediately filters metadata already loaded for
the current box, Sent view, label, collection, or search query. Terms are case-insensitive
and ANDed. Fields are subject, sender, summary, date, labels, collections, and all. Tab and Shift+Tab
cycle fields while the prompt is open.

A local limit does not hydrate message bodies and is not a server search. Scrolling near
the filtered end may read bounded additional pages and apply the same local predicate.
The limit's counts distinguish matching visible rows from all loaded rows.

`/` from a mail list performs a new server search across mail. `/` in the message reader
searches only the loaded thread. Remapping one action does not change the other because
they have different contexts.

On a limited Imbox, `L` selects exactly the visible matching rows; repeating it clears
that exact selection. Bulk actions then operate on the selected IDs rather than silently
falling back to the cursor row.

## Label membership

`y` from a mail list manages labels for the cursor row or selected rows;
`mail.reader.labels` defaults to the same key for the open thread. These contexts are
mutually exclusive and may safely share an alias.

The picker starts with **Filter Labels** focused. Typing performs a local,
case-insensitive literal substring filter; printable keys such as `j`, `k`, and Space
remain text while the field is focused. Tab or Down moves to the choices. There, the resolved
up/down actions navigate, Space stages changes, Enter saves, and `/` or Shift+Tab returns
to the filter. Filtering a staged label out does not discard its stage.

`Create a new label…` changes into an inline name field. Enter creates and applies the
label to the target threads; Escape cancels only the inline draft. Since HEY returns no
created label ID, the TUI refreshes typed label navigation afterward and keeps the picker
open on the newly created checked label. A failed refresh can be retried without sending
the create request again.

The focus actions are `mail.label_membership.focus_choices` and
`mail.label_membership.focus_filter`; like every application action, they can be remapped.

## Defaults changed from older releases

The configurable navigation release deliberately changed several defaults:

- Reply Later is `R` and remains required.
- Mail lists use `j`/`k` as well as arrows.
- `g`/`G` navigate to the loaded ends.
- `l` opens a local limit.
- Label navigation is `7`; `y` remains label membership.

Removed defaults do not remain as hidden aliases. If an old key is still desired, add it
explicitly with `hey config keys set`.
