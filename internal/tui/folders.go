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
	folderPickerCreate
	folderPickerRemoveAll
)

type folderPickerSelection struct {
	kind   folderPickerChoice
	folder mail.Source
}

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
	folderChangeCreate
)

type folderChange struct {
	kind       folderChangeKind
	folder     mail.Source
	name       string
	postingIDs []int64
}

type folderPicker struct {
	plainModal

	postings  []mail.Posting
	folders   []mail.Source
	staged    map[int64]bool // folder ID to desired all/none membership
	removeAll bool
	cursor    int
	offset    int
	height    int
	creating  bool
	input     textinput.Model
	status    string
}

func newFolderPicker(postings []mail.Posting, sources []mail.Source) *folderPicker {
	folders := make([]mail.Source, 0, len(sources))
	for _, source := range sources {
		if source.Kind == mail.KindFolder {
			folders = append(folders, source)
		}
	}
	input := newTextInput()
	input.Prompt = ""
	input.Placeholder = "Label name…"
	return &folderPicker{postings: postings, folders: folders, staged: make(map[int64]bool), input: input}
}

func (p *folderPicker) choices() []folderPickerSelection {
	choices := make([]folderPickerSelection, 0, len(p.folders)+2)
	for _, folder := range p.folders {
		choices = append(choices, folderPickerSelection{kind: folderPickerExisting, folder: folder})
	}
	choices = append(choices, folderPickerSelection{kind: folderPickerCreate})
	if p.anyPostingHasFolders() {
		choices = append(choices, folderPickerSelection{kind: folderPickerRemoveAll})
	}
	return choices
}

func (p *folderPicker) selected() *folderPickerSelection {
	choices := p.choices()
	if p.cursor < 0 || p.cursor >= len(choices) {
		return nil
	}
	return &choices[p.cursor]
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

func (p *folderPicker) startCreate() tea.Cmd {
	p.creating = true
	p.status = ""
	p.input.SetValue("")
	return p.input.Focus()
}

func (p *folderPicker) cancelCreate() {
	p.creating = false
	p.status = ""
	p.input.Blur()
}

func (p *folderPicker) createName() (string, bool) {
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

// Space stages the row under the cursor. Enter commits every stage together; Escape
// closes without handing the view a command, so it cannot accidentally write.
func (p *folderPicker) handleKey(view *mailView, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if msg.Key().Code == tea.KeyEscape {
		if p.creating {
			p.cancelCreate()
			return nil, true
		}
		return nil, false
	}
	if p.creating {
		if view.vc.keys.Action(tuikeymap.ContextMailLabelCreate, msg.String()) == tuikeymap.ActionMailLabelCreateSave {
			name, ok := p.createName()
			if !ok {
				return nil, true
			}
			return view.applyFolderChanges([]folderChange{{kind: folderChangeCreate, name: name, postingIDs: p.allPostingIDs()}}, len(p.postings)), false
		}
		return p.update(msg), true
	}

	switch view.vc.keys.Action(tuikeymap.ContextMailLabelMembership, msg.String()) {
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
		}
		return nil, true
	case tuikeymap.ActionMailLabelMembershipSave:
		return view.applyFolderChanges(p.changes(), len(p.postings)), false
	case tuikeymap.ActionMailLabelMembershipPrevious:
		if p.cursor > 0 {
			p.cursor--
		}
	case tuikeymap.ActionMailLabelMembershipNext:
		if p.cursor < len(p.choices())-1 {
			p.cursor++
		}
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

// handleMsg gives the name field its cursor blinks, and only while it is up.
func (p *folderPicker) handleMsg(msg tea.Msg) (tea.Cmd, bool) {
	if p.creating {
		return p.update(msg), true
	}
	return nil, false
}

func (p *folderPicker) draw(view *mailView) string {
	return p.view(view.vc.styles, view.vc.width)
}

func (p *folderPicker) update(msg tea.Msg) tea.Cmd {
	if !p.creating {
		return nil
	}
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	return cmd
}

func (p *folderPicker) resize(width, height int) {
	p.height = height
	p.input.SetWidth(max(width-16, 10))
	p.ensureVisible()
}

func (p *folderPicker) visibleRows() int {
	return max(p.height-5, 1)
}

func (p *folderPicker) ensureVisible() {
	if p.cursor < p.offset {
		p.offset = p.cursor
	}
	rows := p.visibleRows()
	if p.cursor >= p.offset+rows {
		p.offset = p.cursor - rows + 1
	}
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
	if p.creating {
		b.WriteString(styles.title.Render("Create label"))
		b.WriteString("\n\n")
		b.WriteString(styleMuted.Render("Name: "))
		b.WriteString(p.input.View())
		if p.status != "" {
			b.WriteString("\n\n")
			b.WriteString(lipgloss.NewStyle().Foreground(colorError).Render(p.status))
		}
		return b.String()
	}

	b.WriteString(styles.title.Render(p.title()))
	if len(p.postings) == 1 && p.postings[0].Summary != "" {
		fmt.Fprintf(&b, "\n%s", truncateStr(terminal.SanitizeLine(p.postings[0].Summary), contentWidth))
	}
	b.WriteString("\n\n")
	choices := p.choices()
	end := min(p.offset+p.visibleRows(), len(choices))
	for i := p.offset; i < end; i++ {
		choice := choices[i]
		prefix := "  "
		if i == p.cursor {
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
		case folderPickerCreate:
			label = "+ Create a new label…"
		case folderPickerRemoveAll:
			mark := "[ ]"
			if p.removeAll {
				mark = "[x]"
			}
			label = mark + " Remove all labels"
		}
		label = truncateStr(label, max(contentWidth-lipgloss.Width(prefix), 1))
		if i == p.cursor {
			label = styles.title.Render(label)
		}
		fmt.Fprintf(&b, "%s%s\n", prefix, label)
	}
	return b.String()
}

func (p *folderPicker) helpBindings(view *mailView) []helpBinding {
	if p.creating {
		bindings := resolvedHelpBindings(view.vc.keys, tuikeymap.ActionMailLabelCreateSave)
		return append(bindings, helpBinding{"esc", "back"})
	}
	bindings := resolvedHelpBindings(view.vc.keys,
		tuikeymap.ActionMailLabelMembershipPrevious,
		tuikeymap.ActionMailLabelMembershipNext,
		tuikeymap.ActionMailLabelMembershipStage,
		tuikeymap.ActionMailLabelMembershipSave,
	)
	return append(bindings, helpBinding{"esc", "discard"})
}
