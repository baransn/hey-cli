# Parked: Sent in Mail navigation

## What was implemented

- Added `8 Sent` to the Mail header alongside the numbered HEY destinations.
- Added the configurable `mail.navigation.sent` action, with `8` as its default binding.
- Added an account-scoped `mail.KindSent` source backed by the SDK's existing
  `Topics().GetSent` operation.
- Converted Sent topics into posting-shaped rows so they use the existing Mail list,
  thread reader, search, local-limit, reply, and forward paths.
- Kept Sent posting actions read-only: selection, move, labels, seen/unseen, trash, spam,
  ignore, and bulk reply are hidden and inert because a Sent topic ID is not a posting ID.
- Excluded Sent from posting move destinations and box live-refresh handling.
- Added tests for navigation, remapping, rendering, source identity, first-page reads, and
  the read-only action boundary.
- Updated the README, keybinding documentation, and repository architecture notes.

No HEY SDK changes are included in this parked implementation.

## Open issues

- **Previously Seen should not be displayed.** The current Mail header still places
  `Previously Seen` after `8 Sent`; remove it from the displayed navigation before
  resuming this work.
- **Only the 25 most recent previously sent topics are shown.** The existing SDK's
  `Topics().GetSent` method discards the geared-pagination `Link` header, so the current
  changes cannot load older Sent topics. Supporting older messages would require SDK
  pagination support, which is intentionally deferred while this work is abandoned.
