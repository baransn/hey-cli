package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/basecamp/hey-cli/internal/mail"
	"github.com/basecamp/hey-cli/internal/terminal"
	"github.com/basecamp/hey-cli/internal/tuikeymap"
)

// isOrganizedMailSource reports whether a source is one of the reader's own ways of
// organizing mail rather than one of HEY's boxes. Those page through their own feeds and
// have no box to be told about.
func isOrganizedMailSource(kind mail.Kind) bool {
	return kind == mail.KindFolder || kind == mail.KindCollection
}

type folderPickerChoice int

const (
	folderPickerExisting folderPickerChoice = iota
	folderPickerNoMatches
	folderPickerCreate
	folderPickerRemoveAll
)

type folderPickerSelection struct {
	kind   folderPickerChoice
	folder mail.Source
}

func (s folderPickerSelection) same(other folderPickerSelection) bool {
	return s.kind == other.kind && (s.kind != folderPickerExisting || s.folder.ID == other.folder.ID)
}

func (s folderPickerSelection) selectable() bool { return s.kind != folderPickerNoMatches }

type folderMembershipState int

const (
	folderMembershipNone folderMembershipState = iota
	folderMembershipMixed
	folderMembershipAll
)

type folderChangeKind int

const (
	folderChangeAdd folderChangeKind = iota
	folderChangeRemove
	folderChangeRemoveAll
)

type folderChange struct {
	kind       folderChangeKind
	folder     mail.Source
	name       string
	postingIDs []int64
}

type folderPickerFocus int

const (
	folderPickerFilterFocus folderPickerFocus = iota
	folderPickerChoicesFocus
	folderPickerCreateFocus
)

type folderPicker struct {
	plainModal

	postings  []mail.Posting
	folders   []mail.Source
	staged    map[int64]bool // folder ID to desired all/none membership
	removeAll bool
	cursor    int
	offset    int
	height    int

	focus       folderPickerFocus
	filterInput textinput.Model
	creating    bool
	input       textinput.Model
	status      string
	createBusy  bool
	createSaved bool // the non-idempotent create landed; only source discovery may retry
	createName  string
	knownIDs    map[int64]struct{}
}

func newFolderPicker(postings []mail.Posting, sources []mail.Source) *folderPicker {
	filterInput := textinput.New()
	filterInput.Prompt = ""
	filterInput.Placeholder = "type to filter…"
	_ = filterInput.Focus()

	input := textinput.New()
	input.Prompt = ""
	input.Placeholder = "Label name…"

	picker := &folderPicker{
		postings:    postings,
		folders:     folderSources(sources),
		staged:      make(map[int64]bool),
		focus:       folderPickerFilterFocus,
		filterInput: filterInput,
		input:       input,
	}
	picker.normalizeCursor(folderPickerSelection{})
	return picker
}

func folderSources(sources []mail.Source) []mail.Source {
	folders := make([]mail.Source, 0, len(sources))
	for _, source := range sources {
		if source.Kind == mail.KindFolder {
			folders = append(folders, source)
		}
	}
	return folders
}

func (p *folderPicker) choices() []folderPickerSelection {
	choices := make([]folderPickerSelection, 0, len(p.folders)+3)
	query := strings.ToLower(strings.TrimSpace(p.filterInput.Value()))
	for _, folder := range p.folders {
		if query != "" && !strings.Contains(strings.ToLower(terminal.SanitizeLine(folder.Name)), query) {
			continue
		}
		choices = append(choices, folderPickerSelection{kind: folderPickerExisting, folder: folder})
	}
	if query != "" && len(choices) == 0 {
		choices = append(choices, folderPickerSelection{kind: folderPickerNoMatches})
	}
	choices = append(choices, folderPickerSelection{kind: folderPickerCreate})
	if p.anyPostingHasFolders() {
		choices = append(choices, folderPickerSelection{kind: folderPickerRemoveAll})
	}
	return choices
}

func (p *folderPicker) selected() *folderPickerSelection {
	choices := p.choices()
	if p.cursor < 0 || p.cursor >= len(choices) || !choices[p.cursor].selectable() {
		return nil
	}
	return &choices[p.cursor]
}

func (p *folderPicker) selectedIdentity() folderPickerSelection {
	if selected := p.selected(); selected != nil {
		return *selected
	}
	return folderPickerSelection{}
}

func (p *folderPicker) normalizeCursor(preferred folderPickerSelection) {
	choices := p.choices()
	for i, choice := range choices {
		if choice.selectable() && choice.same(preferred) {
			p.cursor = i
			p.ensureVisible()
			return
		}
	}
	for i, choice := range choices {
		if choice.selectable() {
			p.cursor = i
			p.ensureVisible()
			return
		}
	}
	p.cursor = 0
	p.offset = 0
}

func postingHasFolder(posting mail.Posting, folderID int64) bool {
	for _, folder := range posting.Folders {
		if folder.ID == folderID {
			return true
		}
	}
	return false
}

func (p *folderPicker) anyPostingHasFolders() bool {
	for _, posting := range p.postings {
		if len(posting.Folders) > 0 {
			return true
		}
	}
	return false
}

func (p *folderPicker) membershipState(folderID int64) folderMembershipState {
	members := 0
	for _, posting := range p.postings {
		if postingHasFolder(posting, folderID) {
			members++
		}
	}
	switch {
	case members == 0:
		return folderMembershipNone
	case members == len(p.postings):
		return folderMembershipAll
	default:
		return folderMembershipMixed
	}
}

func (p *folderPicker) effectiveMembershipState(folderID int64) folderMembershipState {
	if p.removeAll {
		return folderMembershipNone
	}
	if desired, staged := p.staged[folderID]; staged {
		if desired {
			return folderMembershipAll
		}
		return folderMembershipNone
	}
	return p.membershipState(folderID)
}

func (p *folderPicker) toggleFolder(folderID int64) {
	p.removeAll = false
	original := p.membershipState(folderID)
	if desired, staged := p.staged[folderID]; staged {
		if original == folderMembershipMixed {
			if desired {
				p.staged[folderID] = false
			} else {
				delete(p.staged, folderID)
			}
			return
		}
		delete(p.staged, folderID)
		return
	}
	p.staged[folderID] = original != folderMembershipAll
}

func (p *folderPicker) toggleRemoveAll() {
	p.removeAll = !p.removeAll
	clear(p.staged)
}

func (p *folderPicker) focusFilter() tea.Cmd {
	p.focus = folderPickerFilterFocus
	p.input.Blur()
	return p.filterInput.Focus()
}

func (p *folderPicker) focusChoices() {
	p.focus = folderPickerChoicesFocus
	p.filterInput.Blur()
	p.input.Blur()
	p.normalizeCursor(p.selectedIdentity())
}

func (p *folderPicker) startCreate() tea.Cmd {
	p.creating = true
	p.createBusy = false
	p.createSaved = false
	p.createName = ""
	p.knownIDs = nil
	p.focus = folderPickerCreateFocus
	p.status = ""
	p.filterInput.Blur()
	p.input.SetValue("")
	return p.input.Focus()
}

func (p *folderPicker) cancelCreate() {
	p.creating = false
	p.createBusy = false
	p.createSaved = false
	p.createName = ""
	p.knownIDs = nil
	p.status = ""
	p.input.Blur()
	p.focusChoices()
}

func (p *folderPicker) createValue() (string, bool) {
	name := strings.TrimSpace(p.input.Value())
	if name == "" {
		p.status = "Enter a label name"
		return "", false
	}
	return name, true
}

func (p *folderPicker) postingIDsMatching(folderID int64, hasFolder bool) []int64 {
	ids := make([]int64, 0, len(p.postings))
	for _, posting := range p.postings {
		if postingHasFolder(posting, folderID) == hasFolder {
			ids = append(ids, posting.ID)
		}
	}
	return ids
}

func (p *folderPicker) changes() []folderChange {
	if p.removeAll {
		ids := make([]int64, 0, len(p.postings))
		for _, posting := range p.postings {
			if len(posting.Folders) > 0 {
				ids = append(ids, posting.ID)
			}
		}
		if len(ids) == 0 {
			return nil
		}
		return []folderChange{{kind: folderChangeRemoveAll, name: "all labels", postingIDs: ids}}
	}

	changes := make([]folderChange, 0, len(p.staged))
	for _, folder := range p.folders {
		desired, staged := p.staged[folder.ID]
		if !staged {
			continue
		}
		kind := folderChangeAdd
		ids := p.postingIDsMatching(folder.ID, false)
		if !desired {
			kind = folderChangeRemove
			ids = p.postingIDsMatching(folder.ID, true)
		}
		if len(ids) > 0 {
			changes = append(changes, folderChange{kind: kind, folder: folder, name: folder.Name, postingIDs: ids})
		}
	}
	return changes
}

// With choices focused, Space stages the row under the cursor and Enter commits every
// stage together. Escape closes without handing the view a command, so it cannot write.
func (p *folderPicker) handleKey(view *mailView, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if msg.Key().Code == tea.KeyEscape {
		if p.creating {
			p.cancelCreate()
			return nil, true
		}
		return nil, false
	}

	if p.creating {
		if p.createBusy {
			return nil, true
		}
		if view.vc.keys.Action(tuikeymap.ContextMailLabelCreate, msg.String()) == tuikeymap.ActionMailLabelCreateSave {
			if p.createSaved {
				p.createBusy = true
				return view.retryCreatedFolderDiscovery(p), true
			}
			name, ok := p.createValue()
			if !ok {
				return nil, true
			}
			p.createBusy = true
			p.createName = name
			p.knownIDs = p.folderIDs()
			p.status = ""
			return view.createFolderFromPicker(p, name), true
		}
		return p.updateCreate(msg), true
	}

	if p.focus == folderPickerFilterFocus {
		if view.vc.keys.Action(tuikeymap.ContextMailLabelFilter, msg.String()) == tuikeymap.ActionMailLabelMembershipFocusChoices {
			p.focusChoices()
			return nil, true
		}
		return p.updateFilter(msg), true
	}

	switch view.vc.keys.Action(tuikeymap.ContextMailLabelMembership, msg.String()) {
	case tuikeymap.ActionMailLabelMembershipFocusFilter:
		return p.focusFilter(), true
	case tuikeymap.ActionMailLabelMembershipStage:
		selection := p.selected()
		if selection == nil {
			return nil, true
		}
		switch selection.kind {
		case folderPickerExisting:
			p.toggleFolder(selection.folder.ID)
		case folderPickerCreate:
			return p.startCreate(), true
		case folderPickerRemoveAll:
			p.toggleRemoveAll()
		case folderPickerNoMatches:
		}
		return nil, true
	case tuikeymap.ActionMailLabelMembershipSave:
		return view.applyFolderChanges(p.changes(), len(p.postings)), false
	case tuikeymap.ActionMailLabelMembershipPrevious:
		p.moveCursor(-1)
	case tuikeymap.ActionMailLabelMembershipNext:
		p.moveCursor(1)
	}
	p.ensureVisible()
	return nil, true
}

func (p *folderPicker) allPostingIDs() []int64 {
	ids := make([]int64, len(p.postings))
	for i, posting := range p.postings {
		ids[i] = posting.ID
	}
	return ids
}

func (p *folderPicker) folderIDs() map[int64]struct{} {
	ids := make(map[int64]struct{}, len(p.folders))
	for _, folder := range p.folders {
		ids[folder.ID] = struct{}{}
	}
	return ids
}

func (p *folderPicker) moveCursor(delta int) {
	choices := p.choices()
	for position := p.cursor + delta; position >= 0 && position < len(choices); position += delta {
		if choices[position].selectable() {
			p.cursor = position
			return
		}
	}
}

// handleMsg gives the focused filter or name field its cursor blinks.
func (p *folderPicker) handleMsg(msg tea.Msg) (tea.Cmd, bool) {
	switch p.focus {
	case folderPickerFilterFocus:
		return p.updateFilter(msg), true
	case folderPickerCreateFocus:
		return p.updateCreate(msg), true
	case folderPickerChoicesFocus:
		return nil, false
	default:
		return nil, false
	}
}

func (p *folderPicker) draw(view *mailView) string {
	return p.view(view.vc.styles, view.vc.width)
}

func (p *folderPicker) updateFilter(msg tea.Msg) tea.Cmd {
	selected := p.selectedIdentity()
	before := p.filterInput.Value()
	var cmd tea.Cmd
	p.filterInput, cmd = p.filterInput.Update(msg)
	if p.filterInput.Value() != before {
		p.normalizeCursor(selected)
	}
	return cmd
}

func (p *folderPicker) updateCreate(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	return cmd
}

func (p *folderPicker) resize(width, height int) {
	p.height = height
	p.filterInput.SetWidth(max(width-5-lipgloss.Width("Filter Labels: "), 1))
	p.input.SetWidth(max(width-9, 1))
	p.ensureVisible()
}

func (p *folderPicker) visibleRows() int {
	return max(p.height-7, 1)
}

func (p *folderPicker) ensureVisible() {
	if p.cursor < p.offset {
		p.offset = p.cursor
	}
	rows := p.visibleRows()
	if p.cursor >= p.offset+rows {
		p.offset = p.cursor - rows + 1
	}
	p.offset = max(p.offset, 0)
}

func (p *folderPicker) title() string {
	if len(p.postings) == 1 {
		return "Label thread"
	}
	return fmt.Sprintf("Label %d selected threads", len(p.postings))
}

func (p *folderPicker) view(styles styles, width int) string {
	contentWidth := max(width-4, 1)
	var b strings.Builder
	b.WriteString(styles.title.Render(p.title()))
	if len(p.postings) == 1 && p.postings[0].Summary != "" {
		fmt.Fprintf(&b, "\n%s", truncateStr(terminal.SanitizeLine(p.postings[0].Summary), contentWidth))
	}
	b.WriteString("\n\n")
	b.WriteString(styleMuted.Render("Filter Labels: "))
	b.WriteString(p.filterInput.View())
	b.WriteString("\n\n")

	choices := p.choices()
	end := min(p.offset+p.visibleRows(), len(choices))
	for i := p.offset; i < end; i++ {
		choice := choices[i]
		prefix := "  "
		if i == p.cursor && choice.selectable() {
			prefix = "› "
		}
		label := ""
		switch choice.kind {
		case folderPickerExisting:
			mark := "[ ]"
			switch p.effectiveMembershipState(choice.folder.ID) {
			case folderMembershipNone:
			case folderMembershipMixed:
				mark = "[-]"
			case folderMembershipAll:
				mark = "[x]"
			}
			if _, staged := p.staged[choice.folder.ID]; staged {
				mark += "*"
			} else {
				mark += " "
			}
			label = mark + terminal.SanitizeLine(choice.folder.Name)
		case folderPickerNoMatches:
			label = "(no labels match filter)"
		case folderPickerCreate:
			if p.creating {
				label = "+ " + p.input.View()
				if p.createBusy {
					progress := "Creating…"
					if p.createSaved {
						progress = "Refreshing…"
					}
					label += "  " + progress
				}
			} else {
				label = "+ Create a new label…"
			}
		case folderPickerRemoveAll:
			mark := "[ ]"
			if p.removeAll {
				mark = "[x]"
			}
			label = mark + " Remove all labels"
		}
		label = truncateStr(label, max(contentWidth-lipgloss.Width(prefix), 1))
		if i == p.cursor && choice.selectable() {
			label = styles.title.Render(label)
		}
		fmt.Fprintf(&b, "%s%s\n", prefix, label)
		if choice.kind == folderPickerCreate && p.creating && p.status != "" {
			status := truncateToWidth(terminal.SanitizeLine(p.status), max(contentWidth-4, 1))
			fmt.Fprintf(&b, "    %s\n", lipgloss.NewStyle().Foreground(colorError).Render(status))
		}
	}
	return b.String()
}

func (p *folderPicker) helpBindings(view *mailView) []helpBinding {
	if p.creating {
		bindings := resolvedHelpBindings(view.vc.keys, tuikeymap.ActionMailLabelCreateSave)
		return append(bindings, helpBinding{"esc", "back"})
	}
	if p.focus == folderPickerFilterFocus {
		bindings := resolvedHelpBindings(view.vc.keys, tuikeymap.ActionMailLabelMembershipFocusChoices)
		return append(bindings, helpBinding{"esc", "discard"})
	}
	bindings := resolvedHelpBindings(view.vc.keys,
		tuikeymap.ActionMailLabelMembershipPrevious,
		tuikeymap.ActionMailLabelMembershipNext,
		tuikeymap.ActionMailLabelMembershipStage,
		tuikeymap.ActionMailLabelMembershipSave,
		tuikeymap.ActionMailLabelMembershipFocusFilter,
	)
	return append(bindings, helpBinding{"esc", "discard"})
}

func (p *folderPicker) creationFailed(err error) {
	p.createBusy = false
	p.createSaved = false
	p.status = errorNotice("Could not create label", err)
	p.focus = folderPickerCreateFocus
	_ = p.input.Focus()
}

func (p *folderPicker) discoveryFailed(err error) {
	p.createBusy = false
	p.createSaved = true
	p.status = errorNotice("Label created; could not refresh labels", err) + " · Enter to retry"
	p.focus = folderPickerCreateFocus
	p.input.Blur()
}

func (p *folderPicker) reconciled(folders []mail.Source, created mail.Source) {
	p.folders = folderSources(folders)
	change := folderChange{kind: folderChangeAdd, folder: created, postingIDs: p.allPostingIDs()}
	for i := range p.postings {
		p.postings[i].Folders = foldersAfterChange(p.postings[i].Folders, change)
	}
	p.creating = false
	p.createBusy = false
	p.createSaved = false
	p.status = ""
	p.input.Blur()
	p.filterInput.SetValue(terminal.SanitizeLine(created.Name))
	p.filterInput.Blur()
	p.focus = folderPickerChoicesFocus
	p.normalizeCursor(folderPickerSelection{kind: folderPickerExisting, folder: created})
}
