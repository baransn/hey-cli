package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/basecamp/hey-cli/internal/mail"
	"github.com/basecamp/hey-cli/internal/tuikeymap"
)

func TestFolderPickerFiltersCaseInsensitiveLiteralSubstrings(t *testing.T) {
	picker := newFolderPicker([]mail.Posting{{ID: 100}}, []mail.Source{
		{ID: 12, Kind: mail.KindFolder, Name: "Receipts"},
		{ID: 13, Kind: mail.KindFolder, Name: "Project kickoff"},
		{ID: 14, Kind: mail.KindFolder, Name: "Travel plans"},
	})
	view := mailWithPostings()
	view.openModal(picker)

	for _, r := range "PROJECT k" {
		view.HandleContentKey(keyPress(string(r)))
	}
	if picker.filterInput.Value() != "PROJECT k" {
		t.Fatalf("filter input = %q, want printable j, k and space", picker.filterInput.Value())
	}
	choices := picker.choices()
	if len(choices) < 2 || choices[0].kind != folderPickerExisting || choices[0].folder.ID != 13 {
		t.Fatalf("filtered choices = %+v, want Project kickoff", choices)
	}
	for _, choice := range choices[1:] {
		if choice.kind == folderPickerExisting {
			t.Errorf("unexpected filtered label %+v", choice.folder)
		}
	}
}

func TestFolderPickerFilterKeepsStagesAndUtilityRows(t *testing.T) {
	picker := newFolderPicker([]mail.Posting{{ID: 100}}, []mail.Source{
		{ID: 12, Kind: mail.KindFolder, Name: "Receipts"},
		{ID: 13, Kind: mail.KindFolder, Name: "Travel plans"},
	})
	view := mailWithPostings()
	view.openModal(picker)

	for _, r := range "rece" {
		view.HandleContentKey(keyPress(string(r)))
	}
	view.HandleContentKey(keyPress("tab"))
	view.HandleContentKey(keyPress("space"))
	if !picker.staged[12] {
		t.Fatal("Receipts was not staged")
	}
	view.HandleContentKey(keyPress("shift+tab"))
	picker.filterInput.SetValue("does not exist")
	picker.normalizeCursor(folderPickerSelection{kind: folderPickerExisting, folder: mail.Source{ID: 12}})

	rendered := stripANSI(picker.view(view.vc.styles, 80))
	if !strings.Contains(rendered, "(no labels match filter)") || !strings.Contains(rendered, "Create a new label") {
		t.Errorf("no-match picker omitted guidance or create row: %q", rendered)
	}
	if !picker.staged[12] {
		t.Error("filtering a staged label out discarded its stage")
	}
}

func TestFolderPickerFocusKeepsTextAndApplicationKeysSeparate(t *testing.T) {
	picker := newFolderPicker([]mail.Posting{{ID: 100}}, []mail.Source{
		{ID: 12, Kind: mail.KindFolder, Name: "Receipts"},
		{ID: 13, Kind: mail.KindFolder, Name: "Travel"},
	})
	view := mailWithPostings()
	view.openModal(picker)

	view.HandleContentKey(keyPress("j"))
	view.HandleContentKey(keyPress(" "))
	view.HandleContentKey(keyPress("k"))
	if picker.filterInput.Value() != "j k" || len(picker.staged) != 0 {
		t.Errorf("filter focus stole text: query=%q cursor=%d staged=%v", picker.filterInput.Value(), picker.cursor, picker.staged)
	}

	picker.filterInput.SetValue("")
	picker.normalizeCursor(folderPickerSelection{kind: folderPickerExisting, folder: mail.Source{ID: 12}})
	view.HandleContentKey(keyPress("tab"))
	view.HandleContentKey(keyPress("j"))
	if picker.cursor != 1 {
		t.Errorf("choice-focused j cursor = %d, want 1", picker.cursor)
	}
	view.HandleContentKey(keyPress("/"))
	if picker.focus != folderPickerFilterFocus {
		t.Errorf("/ focus = %v, want filter", picker.focus)
	}
}

func TestFolderPickerDownArrowMovesFromFilterToChoices(t *testing.T) {
	picker := newFolderPicker([]mail.Posting{{ID: 100}}, []mail.Source{
		{ID: 12, Kind: mail.KindFolder, Name: "Receipts"},
		{ID: 13, Kind: mail.KindFolder, Name: "Travel"},
	})
	view := mailWithPostings()
	view.openModal(picker)
	for _, r := range "rece" {
		view.HandleContentKey(keyPress(string(r)))
	}

	view.HandleContentKey(keyPress("down"))
	selected := picker.selected()
	if picker.focus != folderPickerChoicesFocus || selected == nil || selected.folder.ID != 12 {
		t.Fatalf("Down from filter = focus:%v selected:%#v", picker.focus, selected)
	}
	if picker.filterInput.Value() != "rece" {
		t.Errorf("Down changed filter to %q", picker.filterInput.Value())
	}
}

func TestFolderPickerFocusActionsCanBeRemapped(t *testing.T) {
	picker := newFolderPicker([]mail.Posting{{ID: 100}}, []mail.Source{{ID: 12, Kind: mail.KindFolder, Name: "Receipts"}})
	view := mailWithPostings()
	view.openModal(picker)
	view.vc.keys = remappedKeys(t, map[string][]string{
		tuikeymap.ActionMailLabelMembershipFocusChoices: {"z"},
		tuikeymap.ActionMailLabelMembershipFocusFilter:  {"x"},
	})

	view.HandleContentKey(keyPress("tab"))
	view.HandleContentKey(keyPress("down"))
	if picker.focus != folderPickerFilterFocus {
		t.Fatal("retired Tab or Down still focused choices")
	}
	view.HandleContentKey(keyPress("z"))
	if picker.focus != folderPickerChoicesFocus {
		t.Fatal("remapped choices key did not change focus")
	}
	view.HandleContentKey(keyPress("/"))
	if picker.focus != folderPickerChoicesFocus {
		t.Fatal("retired / still focused filter")
	}
	view.HandleContentKey(keyPress("x"))
	if picker.focus != folderPickerFilterFocus {
		t.Fatal("remapped filter key did not change focus")
	}
}

func TestFolderPickerCreatesWithinTheExistingPicker(t *testing.T) {
	picker := newFolderPicker([]mail.Posting{{ID: 100}}, []mail.Source{{ID: 12, Kind: mail.KindFolder, Name: "Receipts"}})
	view := mailWithPostings()
	view.openModal(picker)

	view.HandleContentKey(keyPress("tab"))
	view.HandleContentKey(keyPress("down"))
	view.HandleContentKey(keyPress("space"))
	picker.input.SetValue("Project receipts")
	rendered := stripANSI(picker.view(view.vc.styles, 80))
	if !picker.creating || !strings.Contains(rendered, "Filter Labels:") || !strings.Contains(rendered, "Receipts") || !strings.Contains(rendered, "Project receipts") {
		t.Errorf("inline create replaced picker content: %q", rendered)
	}
	view.HandleContentKey(keyPress("esc"))
	if picker.creating || folderModal(view) == nil || len(picker.staged) != 0 {
		t.Errorf("cancel inline create = creating:%v modal:%v stages:%v", picker.creating, folderModal(view) != nil, picker.staged)
	}
}

func TestFolderPickerCreateFailureKeepsInlineValueForRetry(t *testing.T) {
	view, _ := mailWithTestServer(t, 500)
	view.HandleContentKey(keyPress("y"))
	view.HandleContentKey(keyPress("tab"))
	view.HandleContentKey(keyPress("space"))
	picker := folderModal(view)
	picker.input.SetValue("Project receipts")

	done := runCmd(view.HandleContentKey(keyPress("enter"))).(folderCreatedMsg)
	view.Update(done)
	if folderModal(view) != picker || !picker.creating || picker.createBusy || picker.input.Value() != "Project receipts" {
		t.Fatalf("failed create discarded inline state: picker=%v creating=%v busy=%v value=%q", folderModal(view) == picker, picker.creating, picker.createBusy, picker.input.Value())
	}
	if !strings.Contains(picker.status, "Could not create label") {
		t.Errorf("create failure status = %q", picker.status)
	}
}

func TestFolderPickerRetriesDiscoveryWithoutCreatingAgain(t *testing.T) {
	view, recorded := mailWithTestServer(t, 204)
	picker := newFolderPicker([]mail.Posting{{ID: 100}}, view.boxes)
	view.openModal(picker)
	picker.creating = true
	picker.createBusy = true
	picker.createName = "Project receipts"
	picker.input.SetValue("Project receipts")
	picker.knownIDs = map[int64]struct{}{}
	view.pendingMutations = 1

	view.Update(folderCreatedMsg{
		picker: picker, sourceID: view.currentBoxID(), sourceKind: view.currentSourceKind(),
		name: "Project receipts", postingIDs: []int64{100}, knownIDs: map[int64]struct{}{},
		discoveryErr: errors.New("navigation unavailable"), mutation: true,
	})
	if !picker.createSaved || picker.createBusy || !strings.Contains(picker.status, "Enter to retry") {
		t.Fatalf("discovery failure state = saved:%v busy:%v status:%q", picker.createSaved, picker.createBusy, picker.status)
	}

	// The create has already landed on the server. Its next navigation read exposes it.
	recorded.body.Folder.Name = "Project receipts"
	done := runCmd(view.HandleContentKey(keyPress("enter"))).(folderCreatedMsg)
	if done.mutation || done.createErr != nil || done.discoveryErr != nil || recorded.path != "" {
		t.Fatalf("discovery retry repeated or failed create: %#v request=%s", done, recorded.path)
	}
	view.Update(done)
	if picker.creating || picker.selected() == nil || picker.selected().folder.ID != 99 {
		t.Errorf("discovery retry did not reconcile picker: creating=%v selected=%#v", picker.creating, picker.selected())
	}
}

func TestNewlyCreatedFolderPrefersRequestedNameAmongConcurrentLabels(t *testing.T) {
	created, err := newlyCreatedFolder([]mail.Source{
		{ID: 12, Kind: mail.KindFolder, Name: "Known"},
		{ID: 13, Kind: mail.KindFolder, Name: "Somebody else's label"},
		{ID: 14, Kind: mail.KindFolder, Name: "Project receipts"},
	}, map[int64]struct{}{12: {}}, "Project receipts")
	if err != nil || created.ID != 14 {
		t.Fatalf("newly created folder = %+v, %v; want 14", created, err)
	}
}

func TestFolderPickerSuppressesDuplicateCreateSubmits(t *testing.T) {
	view, recorded := mailWithTestServer(t, 204)
	view.HandleContentKey(keyPress("y"))
	view.HandleContentKey(keyPress("tab"))
	view.HandleContentKey(keyPress("space"))
	picker := folderModal(view)
	picker.input.SetValue("Project receipts")
	first := view.HandleContentKey(keyPress("enter"))
	second := view.HandleContentKey(keyPress("enter"))
	if first == nil || second != nil || !picker.createBusy || len(recorded.requests) != 0 {
		t.Errorf("duplicate submit state = first:%v second:%v busy:%v requests:%v", first != nil, second != nil, picker.createBusy, recorded.requests)
	}
}
