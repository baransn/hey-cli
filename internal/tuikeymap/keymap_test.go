package tuikeymap

import (
	"strings"
	"testing"
)

func TestDefaultsResolveWithoutConflicts(t *testing.T) {
	keys := Defaults()
	if keys.Empty() {
		t.Fatal("defaults resolved to an empty map")
	}
	if got := keys.Primary(ActionBack); got != "q" {
		t.Errorf("back primary = %q, want q", got)
	}
	if got := keys.Primary(ActionMailListReplyLater); got != "R" {
		t.Errorf("reply later primary = %q, want R", got)
	}
	if got := keys.Label(ActionMailListNext); got != "j/down" {
		t.Errorf("list next aliases = %q, want j/down", got)
	}
	if got := keys.Label(ActionMailListPrevious); got != "k/up" {
		t.Errorf("list previous aliases = %q, want k/up", got)
	}
	if got := keys.Primary(ActionMailListLabels); got != "y" {
		t.Errorf("list label membership primary = %q, want y", got)
	}
	if got := keys.Primary(ActionMailReaderLabels); got != "y" {
		t.Errorf("reader label membership primary = %q, want y", got)
	}
	if got := keys.Primary(ActionMailReaderInfo); got != "I" {
		t.Errorf("reader info primary = %q, want I", got)
	}
	if got := keys.Primary(ActionMailListInfo); got != "I" {
		t.Errorf("list info primary = %q, want I", got)
	}
	if got := keys.Primary(ActionMailListCollections); got != "Y" {
		t.Errorf("collection membership primary = %q, want Y", got)
	}
	if got := keys.Primary(ActionMailListLimit); got != "l" {
		t.Errorf("local limit primary = %q, want l", got)
	}
	if got := keys.Primary(ActionMailListSelectAll); got != "L" {
		t.Errorf("select-all primary = %q, want L", got)
	}
	if got := keys.Primary(ActionMailLabels); got != "7" {
		t.Errorf("label navigation primary = %q, want 7", got)
	}
	if got := keys.Label(ActionMailLabelMembershipFocusChoices); got != "tab/down" {
		t.Errorf("label choices focus aliases = %q, want tab/down", got)
	}
	if got := keys.Primary(ActionMailLabelMembershipFocusFilter); got != "/" {
		t.Errorf("label filter focus primary = %q, want /", got)
	}
	if got := keys.Keys(ActionMailListClearLimit); len(got) != 0 {
		t.Errorf("clear limit defaults = %v, want unbound", got)
	}
	if got := keys.Primary(ActionMailJumpNextMode); got != "tab" {
		t.Errorf("jump destination mode primary = %q, want tab", got)
	}
}

func TestOverrideReplacesDefaults(t *testing.T) {
	keys, err := Resolve(map[string][]string{
		ActionMailReaderMarkUnseen: {"U"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := keys.Primary(ActionMailReaderMarkUnseen); got != "U" {
		t.Errorf("mark unseen primary = %q, want U", got)
	}
	if keys.Matches(ActionMailReaderMarkUnseen, "u") {
		t.Error("old default u still matches after the remap")
	}
	if !keys.Matches(ActionMailListOpen, "enter") {
		t.Error("an unrelated action lost its default")
	}
}

func TestEmptyUnbindsOptionalAction(t *testing.T) {
	keys, err := Resolve(map[string][]string{
		ActionMailListReload: {},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := keys.Keys(ActionMailListReload); len(got) != 0 {
		t.Errorf("reload keys = %v, want none", got)
	}
	if keys.Matches(ActionMailListReload, "ctrl+r") {
		t.Error("an unbound action still matches its old default")
	}
}

func TestRequiredActionCannotBeUnbound(t *testing.T) {
	_, err := Resolve(map[string][]string{
		ActionMailListReplyLater: {},
	})
	if err == nil || !strings.Contains(err.Error(), "must have at least one key") {
		t.Fatalf("error = %v, want the required-action message", err)
	}
}

func TestUnknownActionIsAnError(t *testing.T) {
	_, err := Resolve(map[string][]string{"mail.list.teleport": {"t"}})
	if err == nil || !strings.Contains(err.Error(), "unknown TUI action") || !strings.Contains(err.Error(), "hey config keys defaults") {
		t.Fatalf("error = %v, want unknown action with catalog hint", err)
	}
}

func TestInvalidKeysAreErrors(t *testing.T) {
	for _, key := range []string{"", "esc", "escape", "ctrl+c", "alt+x", "up down", "0x1b", "\x1b", "\u009b", "\u202e", "\u200d"} {
		t.Run(key, func(t *testing.T) {
			_, err := Resolve(map[string][]string{ActionMailListNext: {key}})
			if err == nil {
				t.Fatalf("Resolve accepted key %q", key)
			}
		})
	}
}

func TestDuplicateAliasIsAnError(t *testing.T) {
	_, err := Resolve(map[string][]string{ActionMailListNext: {"j", "j"}})
	if err == nil || !strings.Contains(err.Error(), "repeats key") {
		t.Fatalf("error = %v, want duplicate alias error", err)
	}
}

func TestSameActiveContextConflictIsAnError(t *testing.T) {
	// focus_next lives in context global, Imbox in mail.navigation; the two contexts
	// are active together while the mail list is on screen.
	_, err := Resolve(map[string][]string{
		ActionFocusNext: {"1"},
	})
	if err == nil || !strings.Contains(err.Error(), "conflicts between") {
		t.Fatalf("error = %v, want a cross-context conflict", err)
	}
}

func TestMutuallyExclusiveContextsMayReuseAKey(t *testing.T) {
	// mail.list and mail.reader are never active together, so j can mean next in
	// the list and line-down in the reader.
	_, err := Resolve(map[string][]string{
		ActionMailListNext: {"j"},
	})
	if err != nil {
		t.Fatalf("reuse of j across exclusive contexts failed: %v", err)
	}
}

func TestSingleSpaceCanonicalizesToSpace(t *testing.T) {
	keys, err := Resolve(map[string][]string{
		ActionMailReaderPageDown: {" "},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := keys.Primary(ActionMailReaderPageDown); got != "space" {
		t.Errorf("page down primary = %q, want space", got)
	}
	if !keys.Matches(ActionMailReaderPageDown, " ") || !keys.Matches(ActionMailReaderPageDown, "space") {
		t.Error("space should match both spellings")
	}
}

func TestCanonicalKey(t *testing.T) {
	tests := map[string]string{
		" ":      "space",
		"space":  "space",
		"escape": "esc",
		"esc":    "esc",
		"ctrl+a": "ctrl+a",
		"down":   "down",
	}
	for in, want := range tests {
		if got := CanonicalKey(in); got != want {
			t.Errorf("CanonicalKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestActionLookupRespectsContext(t *testing.T) {
	keys := Defaults()
	if got := keys.Action(ContextMailList, "enter"); got != ActionMailListOpen {
		t.Errorf("enter in mail.list = %q, want open", got)
	}
	if got := keys.Action(ContextMailList, "up"); got != ActionMailListPrevious {
		t.Errorf("up in mail.list = %q, want previous", got)
	}
	if got := keys.Action(ContextMailList, "j"); got != ActionMailListNext {
		t.Errorf("j in mail.list = %q, want next", got)
	}
	if got := keys.Action(ContextMailList, "k"); got != ActionMailListPrevious {
		t.Errorf("k in mail.list = %q, want previous", got)
	}
	if got := keys.Action(ContextMailList, "G"); got != ActionMailListGotoLoadedBottom {
		t.Errorf("G in mail.list = %q, want loaded bottom", got)
	}
	if got := keys.Action(ContextMailList, ";"); got != ActionMailListJump {
		t.Errorf("; in mail.list = %q, want jump", got)
	}
	if got := keys.Action(ContextMailList, "l"); got != ActionMailListLimit {
		t.Errorf("l in mail.list = %q, want limit", got)
	}
	if got := keys.Action(ContextMailList, "L"); got != ActionMailListSelectAll {
		t.Errorf("L in mail.list = %q, want select all", got)
	}
	if got := keys.Action(ContextMailList, "I"); got != ActionMailListInfo {
		t.Errorf("I in mail.list = %q, want message info", got)
	}
	if got := keys.Action(ContextMailReader, "space"); got != ActionMailReaderPageDown {
		t.Errorf("space in mail.reader = %q, want page down", got)
	}
	if got := keys.Action(ContextMailList, "space"); got != ActionMailListSelect {
		t.Errorf("space in mail.list = %q, want select", got)
	}
	if got := keys.Action(ContextMailReader, "j"); got != ActionMailReaderLineDown {
		t.Errorf("j in mail.reader = %q, want line down", got)
	}
	if got := keys.Action(ContextMailReader, "a"); got != ActionMailReaderSetAside {
		t.Errorf("a in mail.reader = %q, want set aside", got)
	}
	if got := keys.Action(ContextMailReader, "I"); got != ActionMailReaderInfo {
		t.Errorf("I in mail.reader = %q, want message info", got)
	}
	if got := keys.Action(ContextMailJumpForm, "tab"); got != ActionMailJumpNextMode {
		t.Errorf("tab in mail.jump_form = %q, want destination mode", got)
	}
}

func TestLabelJoinsAliases(t *testing.T) {
	keys := Defaults()
	if got := keys.Label(ActionMailReaderLineDown); got != "down/j" {
		t.Errorf("line down label = %q, want down/j", got)
	}
	if got := keys.Label(ActionMailListReplyLater); got != "R" {
		t.Errorf("reply later label = %q, want R", got)
	}
	if got := keys.Label("no.such.action"); got != "" {
		t.Errorf("unknown action label = %q, want empty", got)
	}
}

func TestCatalogListsEveryAction(t *testing.T) {
	catalog := Catalog()
	if len(catalog) == 0 {
		t.Fatal("empty catalog")
	}
	found := false
	for _, action := range catalog {
		if action.Name == ActionMailReaderMarkUnseen {
			found = true
			if action.Context != ContextMailReader || action.Description == "" {
				t.Errorf("mark unseen catalog entry = %+v", action)
			}
		}
	}
	if !found {
		t.Error("catalog lacks mail.reader.mark_unseen")
	}
	if Description(ActionMailListReplyLater) == "" {
		t.Error("missing description for reply later")
	}
}

func TestBindingsAreCopied(t *testing.T) {
	keys, err := Resolve(map[string][]string{
		ActionMailListCompose: {"c"},
	})
	if err != nil {
		t.Fatal(err)
	}
	bindings := keys.Bindings()
	bindings[ActionMailListCompose] = []string{"x"}
	if got := keys.Primary(ActionMailListCompose); got != "c" {
		t.Errorf("mutating the returned map changed the resolved map: %q", got)
	}
}
