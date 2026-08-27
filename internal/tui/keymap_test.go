package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	hey "github.com/basecamp/hey-sdk/go/pkg/hey"

	"github.com/basecamp/hey-cli/internal/mail"
	"github.com/basecamp/hey-cli/internal/tuikeymap"
)

// remappedKeys resolves a keymap whose only difference from the defaults is the
// given overrides. Aliases must not collide with any default in a shared active
// set — that is the conflict contract the tests lean on to pick safe keys.
func remappedKeys(t *testing.T, overrides map[string][]string) tuikeymap.Map {
	t.Helper()
	keys, err := tuikeymap.Resolve(overrides)
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

// --- Remapping drives routing and help from the same registry ---

func TestMailReaderRemapTriggersActionAndRetiresOldKey(t *testing.T) {
	v := newMailView(testVC())
	v.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailReaderMarkUnseen: {"U"},
	})
	v.inThread = true
	v.topicPostingID = 100
	v.topicID = 100

	if cmd := v.HandleContentKey(keyPress("u")); cmd != nil {
		t.Error("the old default u still triggers mark unseen after the remap")
	}
	if cmd := v.HandleContentKey(keyPress("U")); cmd == nil {
		t.Error("the remapped key U does not trigger mark unseen")
	}
}

func TestMailListRemapAddsAlias(t *testing.T) {
	keys := remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailListCompose: {"c", "x"},
	})
	for _, key := range []string{"c", "x"} {
		v := newMailView(testVC())
		v.vc.keys = keys
		v.Update(currentPostingsLoaded(v, testPostings()))
		v.HandleContentKey(keyPress(key))
		if !v.CapturingInput() {
			t.Errorf("alias %s did not open the compose form", key)
		}
	}
}

func TestReaderHelpShowsEveryConfiguredAlias(t *testing.T) {
	v := newMailView(testVC())
	v.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailReaderMarkUnseen: {"U", "9"},
	})
	v.inThread = true

	bindings := v.HelpBindings()
	if !hasHelpBinding(bindings, "U/9") {
		t.Errorf("help should show every configured alias: %v", bindings)
	}
}

func TestSectionAndBoxHeadersShowPrimaryAliasOnly(t *testing.T) {
	m := testModel()
	m.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionSectionMail: {"M", "9"},
	})
	items := sectionNavItems(m.vc.keys)
	if items[0].shortcut != "M" {
		t.Errorf("section header shortcut = %q, want the primary alias M", items[0].shortcut)
	}

	m.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailBoxImbox: {"1", "9"},
	})
	boxes := []mail.Source{{Kind: mail.KindBox, ID: 1, BoxKind: hey.BoxKindImbox, Name: "Imbox"}}
	boxItems := boxNavItems(boxes, m.vc.keys)
	if len(boxItems) != 1 || boxItems[0].shortcut != "1" {
		t.Errorf("box header shortcut = %+v, want the primary alias 1", boxItems)
	}
}

func TestRemappedBackKeyExitsThreadAndEscapeStaysHardwired(t *testing.T) {
	m := modelWithBoxes()
	m.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionBack: {"x"},
	})

	m.mailView.inThread = true
	updated, _ := m.Update(keyPress("x"))
	m = updated.(model)
	if m.activeView.InThread() {
		t.Error("the remapped back key x did not exit the thread")
	}

	m.mailView.inThread = true
	updated, _ = m.Update(keyPress("esc"))
	m = updated.(model)
	if m.activeView.InThread() {
		t.Error("escape stopped exiting the thread after a back remap")
	}

	// The old default q no longer goes back.
	m.mailView.inThread = true
	updated, _ = m.Update(keyPress("q"))
	m = updated.(model)
	if !m.activeView.InThread() {
		t.Error("the retired default q still exits the thread")
	}
}

func TestCtrlCRemainsHardwiredDespiteOverrides(t *testing.T) {
	m := modelWithBoxes()
	m.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailListSearch: {"/"},
	})

	updated, _ := m.Update(keyPress("ctrl+c"))
	m = updated.(model)
	if !m.ctrlCOnce {
		t.Fatal("first ctrl+c should arm the quit chord")
	}
	_, cmd := m.Update(keyPress("ctrl+c"))
	if cmd == nil {
		t.Fatal("double ctrl+c should return a quit cmd")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Errorf("double ctrl+c produced %T, want tea.QuitMsg", cmd())
	}
}

func TestFocusKeysRouteThroughTheRegistry(t *testing.T) {
	m := modelWithBoxes()
	m.focus = rowSection
	m.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionFocusNext: {"home"},
	})

	updated, _ := m.Update(keyPress("home"))
	m = updated.(model)
	if m.focus != rowSubnav {
		t.Errorf("remapped focus_next home left focus at %d, want rowSubnav", m.focus)
	}
	// The retired default tab no longer moves focus.
	updated, _ = m.Update(keyPress("tab"))
	m = updated.(model)
	if m.focus != rowSubnav {
		t.Errorf("retired default tab moved focus to %d", m.focus)
	}
}

func TestFormStillReceivesPrintableKeysAfterRemap(t *testing.T) {
	m := modelWithBoxes()
	m.focus = rowContent
	m.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailListOpen: {"o"},
	})

	updated, _ := m.Update(keyPress("/"))
	m = updated.(model)
	if searchModal(m.mailView) == nil || !m.mailView.CapturingInput() {
		t.Fatal("/ should open the search form")
	}

	// o is the remapped open key, but a form owns printable keys first: it must
	// type into the field rather than open the selected posting.
	updated, _ = m.Update(keyPress("o"))
	m = updated.(model)
	if searchModal(m.mailView) == nil || !m.mailView.CapturingInput() {
		t.Error("a printable key closed or escaped the form")
	}
}

func TestAccountSwitchPreservesConfiguredMap(t *testing.T) {
	m := newModel()
	m.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionSectionMail: {"9"},
	})
	client := hey.NewClient(&hey.Config{BaseURL: "http://localhost:1234"}, &hey.StaticTokenProvider{Token: "x"})

	updated, initCmd := m.applyMailAccount(mailAccountChoice{id: 2, label: "Work"}, client)
	m = updated.(model)
	if got := m.vc.keys.Action(tuikeymap.ContextGlobal, "9"); got != tuikeymap.ActionSectionMail {
		t.Fatalf("account switch dropped the keymap: 9 resolves to %q", got)
	}
	if initCmd == nil {
		t.Error("account switch did not restart the active view")
	}
}

func TestMailNavRemapChangesBoxShortcuts(t *testing.T) {
	m := modelWithBoxes()
	m.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailBoxFeed: {"i"},
	})

	m.mailView.inThread = true
	updated, _ := m.Update(keyPress("i"))
	m = updated.(model)
	if m.activeView.InThread() {
		t.Error("the remapped feed key i did not switch boxes")
	}

	m.mailView.inThread = true
	updated, _ = m.Update(keyPress("2"))
	m = updated.(model)
	if !m.activeView.InThread() {
		t.Error("the retired default 2 still switches boxes")
	}
}

// The reader's scrolling acts through the registry's line/page/half-page actions; the
// migration to named actions must not change what j, space, b or d do to the viewport.
func TestMailReaderScrollKeysMoveTheViewport(t *testing.T) {
	v := newMailView(testVC())
	v.inThread = true
	v.topicViewport.SetContent(strings.Repeat("line\n", 200))
	v.topicViewport.SetHeight(15)

	before := v.topicViewport.YOffset()
	if cmd := v.HandleContentKey(keyPress("j")); cmd != nil {
		t.Errorf("line down produced a command: %v", cmd)
	}
	if got := v.topicViewport.YOffset(); got <= before {
		t.Errorf("j did not scroll down: %d → %d", before, got)
	}

	before = v.topicViewport.YOffset()
	v.HandleContentKey(keyPress("space"))
	if got := v.topicViewport.YOffset(); got <= before {
		t.Errorf("space did not page down: %d → %d", before, got)
	}

	before = v.topicViewport.YOffset()
	v.HandleContentKey(keyPress("b"))
	if got := v.topicViewport.YOffset(); got >= before {
		t.Errorf("b did not page up: %d → %d", before, got)
	}

	before = v.topicViewport.YOffset()
	v.HandleContentKey(keyPress("d"))
	if got := v.topicViewport.YOffset(); got <= before {
		t.Errorf("d did not half-page down: %d → %d", before, got)
	}
}

// A self-inflicted regression guard: remapping help rows hands the bottom bar the
// same key the router resolves, so the two cannot drift apart.
func TestModelHelpMatchesResolvedKeys(t *testing.T) {
	m := modelWithBoxes()
	m.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailListOpen: {"o"},
	})
	m.updateHelpBindings()

	keys := make(map[string]bool)
	for _, binding := range m.help.bindings {
		keys[binding.key] = true
	}
	for _, want := range []string{"↑ ↓", "o", "tab", "shift+tab"} {
		if !keys[want] {
			t.Errorf("help is missing %q after the remap: %v", want, m.help.bindings)
		}
	}
}
