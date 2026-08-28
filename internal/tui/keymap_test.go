package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/basecamp/hey-sdk/go/pkg/generated"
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

func TestMailReaderInfoRemapDrivesStatusAndHelp(t *testing.T) {
	v := newMailView(testVC())
	v.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailReaderInfo: {"z"},
	})
	v.inThread = true
	v.topicID = 100
	v.entries = []mail.Entry{{ID: 501, Creator: mail.Contact{Name: "Jane Doe"}}}
	v.rebuildTopicContent()

	v.HandleContentKey(keyPress("I"))
	if strings.Contains(v.Status(), "Thread ID:") {
		t.Error("the retired reader info key still changed status")
	}
	v.HandleContentKey(keyPress("z"))
	if !strings.Contains(v.Status(), "Thread ID: 100-501") || !hasHelpBinding(v.HelpBindings(), "z") {
		t.Errorf("remapped reader info = status:%q help:%v", v.Status(), v.HelpBindings())
	}
}

func TestMailListInfoRemapDrivesStatusAndHelp(t *testing.T) {
	v := mailWithPostings()
	v.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailListInfo: {"z"},
	})

	v.HandleContentKey(keyPress("I"))
	if strings.Contains(v.Status(), "Thread ID:") {
		t.Error("the retired list info key still changed status")
	}
	v.HandleContentKey(keyPress("z"))
	if !strings.Contains(v.Status(), "Thread ID:") || !hasHelpBinding(v.HelpBindings(), "z") {
		t.Errorf("remapped list info = status:%q help:%v", v.Status(), v.HelpBindings())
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
	if !slices.ContainsFunc(v.HelpBindings(), func(binding helpBinding) bool {
		return strings.Contains(stripANSI(binding.key), "z")
	}) {
		t.Errorf("screener help omitted the remapped alias: %v", v.HelpBindings())
	}
}

func TestCalendarRemapRetiresOldShortcut(t *testing.T) {
	v := calendarWithRecordings()
	v.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionCalendarNextView: {"z"},
	})
	before := v.viewMode
	v.HandleContentKey(keyPress("v"))
	if v.viewMode != before {
		t.Error("the retired calendar-view key still changed views")
	}
	v.HandleContentKey(keyPress("z"))
	if v.viewMode == before {
		t.Error("the remapped calendar-view key did not change views")
	}
	if !hasHelpBinding(v.HelpBindings(), "z") {
		t.Errorf("calendar help omitted the remapped alias: %v", v.HelpBindings())
	}
}

func TestJournalListRemapDrivesNavigationAndHelp(t *testing.T) {
	v := loadedJournalView(journalEntries(2))
	v.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionJournalLineDown: {"z"},
	})

	v.HandleContentKey(keyPress("j"))
	if v.list.cursor != 0 {
		t.Error("the retired journal next key still moved the cursor")
	}
	v.HandleContentKey(keyPress("z"))
	if v.list.cursor != 1 {
		t.Errorf("remapped journal next cursor = %d, want 1", v.list.cursor)
	}
	if !hasHelpBinding(v.HelpBindings(), "z") {
		t.Errorf("journal help omitted the remapped alias: %v", v.HelpBindings())
	}
}

func TestHelpToggleRemapRetiresQuestionMark(t *testing.T) {
	m := modelWithBoxes()
	m.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionToggleHelp: {"z"},
	})

	updated, _ := m.Update(keyPress("?"))
	m = updated.(model)
	if m.help.hidden {
		t.Error("the retired help key still hid help")
	}
	updated, _ = m.Update(keyPress("z"))
	m = updated.(model)
	if !m.help.hidden {
		t.Error("the remapped help key did not hide help")
	}
}

func TestContactDetailViewportRemapRetiresOldShortcut(t *testing.T) {
	v := newContactsView(testVC())
	v.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionContactsDetailLineDown: {"z"},
	})
	v.inDetail = true
	v.detailView.SetWidth(40)
	v.detailView.SetHeight(2)
	v.detailView.SetContent(strings.Repeat("line\n", 20))

	v.HandleContentKey(keyPress("j"))
	if v.detailView.YOffset() != 0 {
		t.Error("the retired contact-detail line-down key still scrolled")
	}
	v.HandleContentKey(keyPress("z"))
	if v.detailView.YOffset() != 1 {
		t.Errorf("remapped contact-detail line-down offset = %d", v.detailView.YOffset())
	}
}

func TestAccountPickerRemapRetiresOldShortcut(t *testing.T) {
	m := testModel()
	m.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionAccountPickerNext: {"z"},
	})
	m.mailAccountPicker = true
	m.mailAccounts = []mailAccountChoice{{label: "All Accounts"}, {id: 9, label: "jane@example.com"}}

	updated, _ := m.handleMailAccountKey(keyPress("j"))
	m = updated.(model)
	if m.mailAccountCursor != 0 {
		t.Error("the retired account-picker key still moved the cursor")
	}
	updated, _ = m.handleMailAccountKey(keyPress("z"))
	m = updated.(model)
	if m.mailAccountCursor != 1 {
		t.Error("the remapped account-picker key did not move the cursor")
	}
}

func TestMailPickerRemapsRetireOldNavigationKeys(t *testing.T) {
	sources := []mail.Source{
		{ID: 1, Kind: mail.KindBox, BoxKind: hey.BoxKindImbox, Name: "Imbox"},
		{ID: 2, Kind: mail.KindBox, BoxKind: hey.BoxKindFeed, Name: "The Feed"},
		{ID: 3, Kind: mail.KindBox, BoxKind: hey.BoxKindTrail, Name: "Paper Trail"},
		{ID: 11, Kind: mail.KindFolder, Name: "Receipts"},
		{ID: 12, Kind: mail.KindFolder, Name: "Travel"},
		{ID: 21, Kind: mail.KindCollection, Name: "Kitchen"},
		{ID: 22, Kind: mail.KindCollection, Name: "Project Apollo"},
	}
	posting := mail.Posting{ID: 100, TopicID: 100}
	tests := []struct {
		name   string
		action string
		open   func() (modal, func() int)
	}{
		{"move", tuikeymap.ActionMailMovePickerNext, func() (modal, func() int) {
			picker := newMovePicker(posting, sources, sources[0])
			return picker, func() int { return picker.cursor }
		}},
		{"labels", tuikeymap.ActionMailLabelPickerNext, func() (modal, func() int) {
			picker := newLabelPicker(sources, 0)
			return picker, func() int { return picker.cursor }
		}},
		{"collection navigation", tuikeymap.ActionMailCollectionPickerNext, func() (modal, func() int) {
			picker := newCollectionNavPicker(sources, 0)
			return picker, func() int { return picker.cursor }
		}},
		{"collection membership", tuikeymap.ActionMailCollectionMembershipNext, func() (modal, func() int) {
			picker := newCollectionMembershipPicker(posting, sources)
			return picker, func() int { return picker.cursor }
		}},
		{"label membership", tuikeymap.ActionMailLabelMembershipNext, func() (modal, func() int) {
			picker := newFolderPicker([]mail.Posting{posting}, sources)
			picker.focusChoices()
			return picker, func() int { return picker.cursor }
		}},
		{"cover", tuikeymap.ActionMailCoverPickerNext, func() (modal, func() int) {
			picker := newCoverPicker(coverNone)
			return picker, func() int { return picker.cursor }
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			view := newMailView(testVC())
			view.vc.keys = remappedKeys(t, map[string][]string{testCase.action: {"z"}})
			picker, cursor := testCase.open()
			_, _ = picker.handleKey(view, keyPress("down"))
			if cursor() != 0 {
				t.Error("the retired down key still moved the picker")
			}
			_, _ = picker.handleKey(view, keyPress("z"))
			if cursor() != 1 {
				t.Error("the remapped picker key did not move the cursor")
			}
			if !hasHelpBinding(picker.helpBindings(view), "z") {
				t.Errorf("picker help omitted the remapped alias: %v", picker.helpBindings(view))
			}
		})
	}
}

func TestTextFormSubmitRemapsRetireOldShortcuts(t *testing.T) {
	t.Run("compose", func(t *testing.T) {
		view := newMailView(testVC())
		view.vc.keys = remappedKeys(t, map[string][]string{tuikeymap.ActionMailComposeSend: {"z"}})
		form := newComposeForm(composeNew, view.vc.styles)
		form.inputs[fieldTo].SetValue("jane@example.com")
		form.inputs[fieldSubject].SetValue("Quarterly planning")
		form.body.SetValue("Here is the update.")
		_, _ = form.handleKey(view, ctrlS())
		if form.sending {
			t.Error("the retired compose submit key still sent")
		}
		cmd, _ := form.handleKey(view, keyPress("z"))
		if !form.sending || cmd == nil {
			t.Error("the remapped compose submit key did not send")
		}
		if !hasHelpBinding(form.helpBindings(view), "z") {
			t.Errorf("compose help omitted the remapped key: %v", form.helpBindings(view))
		}
	})

	t.Run("contact", func(t *testing.T) {
		keys := remappedKeys(t, map[string][]string{tuikeymap.ActionContactsFormSave: {"z"}})
		form := newContactForm(contactFormAdd, Contact{}, newStyles())
		form.inputs[contactFieldName].SetValue("Jane Doe")
		form.inputs[contactFieldEmail].SetValue("jane@example.com")
		_, submit := form.handleKey(keys, ctrlS())
		if submit || form.saving {
			t.Error("the retired contact submit key still saved")
		}
		_, submit = form.handleKey(keys, keyPress("z"))
		if !submit || !form.saving {
			t.Error("the remapped contact submit key did not save")
		}
	})

	t.Run("contact note", func(t *testing.T) {
		keys := remappedKeys(t, map[string][]string{tuikeymap.ActionContactsNoteFormSave: {"z"}})
		form := newContactNoteForm(7, "Private note", newStyles())
		_, submit := form.handleKey(keys, ctrlS())
		if submit || form.saving {
			t.Error("the retired note submit key still saved")
		}
		_, submit = form.handleKey(keys, keyPress("z"))
		if !submit || !form.saving {
			t.Error("the remapped note submit key did not save")
		}
	})

	t.Run("habit", func(t *testing.T) {
		keys := remappedKeys(t, map[string][]string{tuikeymap.ActionCalendarHabitFormSave: {"z"}})
		form := newHabitForm(habitFormCreate, Recording{}, newStyles())
		form.name.SetValue("Morning strength training")
		_, submit := form.handleKey(keys, ctrlS())
		if submit || form.saving {
			t.Error("the retired habit submit key still saved")
		}
		_, submit = form.handleKey(keys, keyPress("z"))
		if !submit || !form.saving {
			t.Error("the remapped habit submit key did not save")
		}
	})
}

func TestCommandFormRemapsRetireOldEnterKeys(t *testing.T) {
	t.Run("mail search", func(t *testing.T) {
		view := newMailView(testVC())
		view.vc.keys = remappedKeys(t, map[string][]string{tuikeymap.ActionMailSearchSubmit: {"z"}})
		form := newMailSearchForm("Quarterly planning", view.vc.styles)
		if _, stays := form.handleKey(view, keyPress("enter")); !stays {
			t.Error("the retired search submit key closed the form")
		}
		if cmd, stays := form.handleKey(view, keyPress("z")); stays || cmd == nil {
			t.Error("the remapped search submit key did not submit")
		}
	})

	t.Run("reader search", func(t *testing.T) {
		view := newMailView(testVC())
		view.vc.keys = remappedKeys(t, map[string][]string{tuikeymap.ActionMailReaderSearchSubmit: {"z"}})
		form := newReaderSearchForm("planning", view.vc.styles)
		if _, stays := form.handleKey(view, keyPress("enter")); !stays {
			t.Error("the retired reader-search key closed the form")
		}
		if _, stays := form.handleKey(view, keyPress("z")); stays {
			t.Error("the remapped reader-search key did not apply")
		}
	})

	t.Run("jump", func(t *testing.T) {
		view := mailWithPostings()
		view.vc.keys = remappedKeys(t, map[string][]string{tuikeymap.ActionMailJumpSubmit: {"z"}})
		form := newListJumpForm()
		form.input.SetValue("1")
		if _, stays := form.handleKey(view, keyPress("enter")); !stays {
			t.Error("the retired jump key closed the form")
		}
		if _, stays := form.handleKey(view, keyPress("z")); stays {
			t.Error("the remapped jump key did not submit")
		}
	})

	t.Run("limit", func(t *testing.T) {
		view := mailWithPostings()
		view.vc.keys = remappedKeys(t, map[string][]string{
			tuikeymap.ActionMailLimitApply:     {"z"},
			tuikeymap.ActionMailLimitNextField: {"N"},
		})
		form := newListLimitForm(listLimit{})
		form.input.SetValue("planning")
		if _, stays := form.handleKey(view, keyPress("enter")); !stays {
			t.Error("the retired limit apply key closed the form")
		}
		before := form.field
		_, _ = form.handleKey(view, keyPress("N"))
		if form.field == before {
			t.Error("the remapped limit field key did not cycle")
		}
		if _, stays := form.handleKey(view, keyPress("z")); stays {
			t.Error("the remapped limit apply key did not submit")
		}
	})
}

func TestBulkReplyAndNestedFormRemaps(t *testing.T) {
	t.Run("bulk reply", func(t *testing.T) {
		view := newMailView(testVC())
		view.vc.keys = remappedKeys(t, map[string][]string{
			tuikeymap.ActionMailBulkReplyPreviewWrite: {"z"},
			tuikeymap.ActionMailBulkReplySend:         {"z"},
		})
		form := newBulkReplyForm([]int64{100}, &generated.BulkReplyDraft{}, false, view.vc.styles)
		_, _ = form.handleKey(view, keyPress("enter"))
		if form.composing {
			t.Error("the retired bulk-preview key still opened the editor")
		}
		_, _ = form.handleKey(view, keyPress("z"))
		if !form.composing {
			t.Fatal("the remapped bulk-preview key did not open the editor")
		}
		form.body.SetValue("Here is the update.")
		_, _ = form.handleKey(view, ctrlS())
		if form.sending {
			t.Error("the retired bulk-send key still sent")
		}
		cmd, _ := form.handleKey(view, keyPress("z"))
		if !form.sending || cmd == nil {
			t.Error("the remapped bulk-send key did not send")
		}
	})

	t.Run("label create", func(t *testing.T) {
		view := mailWithPostings()
		view.vc.keys = remappedKeys(t, map[string][]string{tuikeymap.ActionMailLabelCreateSave: {"z"}})
		picker := newFolderPicker([]mail.Posting{{ID: 100}}, nil)
		picker.creating = true
		picker.input.SetValue("Receipts")
		if _, stays := picker.handleKey(view, keyPress("enter")); !stays {
			t.Error("the retired label-create key closed the form")
		}
		if cmd, stays := picker.handleKey(view, keyPress("z")); !stays || cmd == nil || !picker.createBusy {
			t.Error("the remapped label-create key did not submit inline")
		}
	})

	t.Run("time categories", func(t *testing.T) {
		view := newCalendarView(testVC())
		view.vc.keys = remappedKeys(t, map[string][]string{
			tuikeymap.ActionTimeCategoriesCreate: {"z"},
			tuikeymap.ActionTimeCategoryFormSave: {"z"},
		})
		view.timeTrackCategories = newTimeTrackCategoryManager()
		view.HandleContentKey(keyPress("n"))
		if view.timeTrackCategories.mode != timeTrackCategoryBrowse {
			t.Error("the retired category-create key still opened the form")
		}
		view.HandleContentKey(keyPress("z"))
		if view.timeTrackCategories.mode != timeTrackCategoryCreate {
			t.Fatal("the remapped category-create key did not open the form")
		}
		view.timeTrackCategories.input.SetValue("Client work")
		view.HandleContentKey(keyPress("enter"))
		if view.timeTrackCategories.mode != timeTrackCategoryCreate {
			t.Error("the retired category-save key closed the form")
		}
		if cmd := view.HandleContentKey(keyPress("z")); cmd == nil || view.timeTrackCategories.mode != timeTrackCategoryBrowse {
			t.Error("the remapped category-save key did not submit")
		}
	})
}

func TestReaderHelpShowsEveryConfiguredAlias(t *testing.T) {
	v := newMailView(testVC())
	v.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailReaderMarkUnseen: {"U", "0"},
	})
	v.inThread = true

	bindings := v.HelpBindings()
	if !hasHelpBinding(bindings, "U/0") {
		t.Errorf("help should show every configured alias: %v", bindings)
	}
}

func TestSectionAndBoxHeadersShowPrimaryAliasOnly(t *testing.T) {
	m := testModel()
	m.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionSectionMail: {"M", "0"},
	})
	items := sectionNavItems(m.vc.keys)
	if items[0].shortcut != "M" {
		t.Errorf("section header shortcut = %q, want the primary alias M", items[0].shortcut)
	}

	m.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailBoxImbox: {"1", "0"},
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
		tuikeymap.ActionFocusNext: {"insert"},
	})

	updated, _ := m.Update(keyPress("insert"))
	m = updated.(model)
	if m.focus != rowSubnav {
		t.Errorf("remapped focus_next insert left focus at %d, want rowSubnav", m.focus)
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
		tuikeymap.ActionSectionMail: {"0"},
	})
	client := hey.NewClient(&hey.Config{BaseURL: "http://localhost:1234"}, &hey.StaticTokenProvider{Token: "x"})

	updated, initCmd := m.applyMailAccount(mailAccountChoice{id: 2, label: "Work"}, client)
	m = updated.(model)
	if got := m.vc.keys.Action(tuikeymap.ContextGlobal, "0"); got != tuikeymap.ActionSectionMail {
		t.Fatalf("account switch dropped the keymap: 0 resolves to %q", got)
	}
	if initCmd == nil {
		t.Error("account switch did not restart the active view")
	}
}

func TestMailNavRemapChangesBoxShortcuts(t *testing.T) {
	m := modelWithBoxes()
	m.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailBoxFeed: {"0"},
	})

	m.mailView.inThread = true
	updated, _ := m.Update(keyPress("0"))
	m = updated.(model)
	if m.activeView.InThread() {
		t.Error("the remapped feed key 0 did not switch boxes")
	}

	m.mailView.inThread = true
	updated, _ = m.Update(keyPress("2"))
	m = updated.(model)
	if !m.activeView.InThread() {
		t.Error("the retired default 2 still switches boxes")
	}
}

func TestMailNavRemapsSentAndRetiresEight(t *testing.T) {
	m := modelWithBoxes()
	m.mailView.boxes = orderBoxes(append(m.mailView.boxes, mail.SentSource()))
	m.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailSent: {"0"},
	})

	m.mailView.inThread = true
	updated, _ := m.Update(keyPress("0"))
	m = updated.(model)
	if m.activeView.InThread() || m.mailView.currentSourceKind() != mail.KindSent {
		t.Error("the remapped Sent key 0 did not open Sent")
	}

	m.mailView.inThread = true
	updated, _ = m.Update(keyPress("8"))
	m = updated.(model)
	if !m.activeView.InThread() {
		t.Error("the retired default 8 still opens Sent")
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
		tuikeymap.ActionMailReaderSearch:     {"insert"},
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
	v.HandleContentKey(keyPress("insert"))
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
