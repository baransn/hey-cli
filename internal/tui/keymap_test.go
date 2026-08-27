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

func TestContactsListRemapDrivesNavigationAndHelp(t *testing.T) {
	v := newContactsView(testVC())
	v.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionContactsListNext:     {"z"},
		tuikeymap.ActionContactsListPageDown: {"P"},
	})
	v.loaded = true
	v.list.setContacts([]Contact{{ID: 1}, {ID: 2}})

	v.HandleContentKey(keyPress("j"))
	if v.list.cursor != 0 {
		t.Error("the retired contact-list default j still moved the cursor")
	}
	v.HandleContentKey(keyPress("z"))
	if v.list.cursor != 1 {
		t.Error("the remapped contact-list next action did not move the cursor")
	}
	if !hasHelpBinding(v.HelpBindings(), "P") {
		t.Errorf("contact help omitted the remapped page alias: %v", v.HelpBindings())
	}
}

func TestContactsDetailRemapRetiresOldShortcut(t *testing.T) {
	v := newContactsView(testVC())
	v.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionContactsDetailEdit: {"E"},
	})
	v.inDetail = true
	v.detail = Contact{ID: 7, Name: "Jane Doe", EmailAddress: "jane@example.com"}

	v.HandleContentKey(keyPress("e"))
	if v.contactForm != nil {
		t.Error("the retired detail edit key still opened the form")
	}
	v.HandleContentKey(keyPress("E"))
	if v.contactForm == nil {
		t.Error("the remapped detail edit key did not open the form")
	}
}

func TestScreenerRemapDrivesDecisionAndHelp(t *testing.T) {
	v := newScreenerView(testVC())
	v.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionScreenerScreenIn: {"z"},
	})
	v.pending.setRows([]screenerRow{{id: 1, name: "Jane Doe"}}, "")

	v.HandleContentKey(keyPress("y"))
	if v.mutations != 0 {
		t.Error("the retired screen-in key still started a decision")
	}
	if cmd := v.HandleContentKey(keyPress("z")); cmd == nil || v.mutations != 1 {
		t.Error("the remapped screen-in key did not start a decision")
	}
	if !hasHelpBinding(v.HelpBindings(), "z") {
		t.Errorf("screener help omitted the remapped alias: %v", v.HelpBindings())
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
		tuikeymap.ActionBack: {"z"},
	})

	m.mailView.inThread = true
	updated, _ := m.Update(keyPress("z"))
	m = updated.(model)
	if m.activeView.InThread() {
		t.Error("the remapped back key z did not exit the thread")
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

func TestMailReaderNavigationKeysMoveTheViewport(t *testing.T) {
	v := newMailView(testVC())
	v.inThread = true
	v.topicViewport.SetContent(strings.Repeat("line\n", 200))
	v.topicViewport.SetHeight(15)

	v.HandleContentKey(keyPress("j"))
	if got := v.topicViewport.YOffset(); got != 1 {
		t.Errorf("j offset = %d, want 1", got)
	}
	v.HandleContentKey(keyPress("space"))
	if got := v.topicViewport.YOffset(); got != 16 {
		t.Errorf("space offset = %d, want 16", got)
	}
	v.HandleContentKey(keyPress("b"))
	if got := v.topicViewport.YOffset(); got != 1 {
		t.Errorf("b offset = %d, want 1", got)
	}
	v.HandleContentKey(keyPress("d"))
	if got := v.topicViewport.YOffset(); got != 8 {
		t.Errorf("d offset = %d, want 8", got)
	}
	v.HandleContentKey(keyPress("ctrl+u"))
	if got := v.topicViewport.YOffset(); got != 1 {
		t.Errorf("ctrl+u offset = %d, want 1", got)
	}
	v.HandleContentKey(keyPress("G"))
	if !v.topicViewport.AtBottom() {
		t.Fatalf("G did not go to the bottom: %d", v.topicViewport.YOffset())
	}
	bottom := v.topicViewport.YOffset()
	v.HandleContentKey(keyPress("space"))
	if got := v.topicViewport.YOffset(); got != bottom {
		t.Errorf("page down at bottom moved %d → %d", bottom, got)
	}
	v.HandleContentKey(keyPress("g"))
	if !v.topicViewport.AtTop() {
		t.Errorf("g did not go to the top: %d", v.topicViewport.YOffset())
	}
}

func TestMailReaderNavigationUsesRemappedActions(t *testing.T) {
	v := newMailView(testVC())
	v.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailReaderGotoBottom: {"end"},
		tuikeymap.ActionMailReaderSearch:     {"?"},
	})
	v.inThread = true
	v.topicViewport.SetContent(strings.Repeat("line\n", 200))
	v.topicViewport.SetHeight(15)

	v.HandleContentKey(keyPress("G"))
	if !v.topicViewport.AtTop() {
		t.Error("retired G binding still went to the bottom")
	}
	v.HandleContentKey(keyPress("end"))
	if !v.topicViewport.AtBottom() {
		t.Error("remapped end binding did not go to the bottom")
	}
	v.HandleContentKey(keyPress("/"))
	if v.CapturingInput() {
		t.Error("retired / binding still opened reader search")
	}
	v.HandleContentKey(keyPress("?"))
	if !v.CapturingInput() {
		t.Error("remapped ? binding did not open reader search")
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
	for _, want := range []string{"k/↑ j/↓", "o", "tab", "shift+tab"} {
		if !keys[want] {
			t.Errorf("help is missing %q after the remap: %v", want, m.help.bindings)
		}
	}
}
