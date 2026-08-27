package tui

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/basecamp/hey-cli/internal/mail"
	"github.com/basecamp/hey-cli/internal/tuikeymap"
)

type listLimitField string

const (
	listLimitSubject     listLimitField = "subject"
	listLimitSender      listLimitField = "sender"
	listLimitSummary     listLimitField = "summary"
	listLimitDate        listLimitField = "date"
	listLimitLabels      listLimitField = "labels"
	listLimitCollections listLimitField = "collections"
	listLimitAll         listLimitField = "all"
)

var listLimitFields = []listLimitField{
	listLimitSubject,
	listLimitSender,
	listLimitSummary,
	listLimitDate,
	listLimitLabels,
	listLimitCollections,
	listLimitAll,
}

type listLimit struct {
	field listLimitField
	query string
}

func (l listLimit) normalized() listLimit {
	valid := false
	for _, field := range listLimitFields {
		if l.field == field {
			valid = true
			break
		}
	}
	if !valid {
		l.field = listLimitSubject
	}
	return l
}

func (l listLimit) active() bool {
	return strings.TrimSpace(l.query) != ""
}

func (l listLimit) matches(posting mail.Posting) bool {
	if !l.active() {
		return true
	}
	l = l.normalized()
	fields := l.matchFields(posting)
	for _, term := range strings.Fields(strings.ToLower(l.query)) {
		matched := false
		for _, field := range fields {
			if strings.Contains(strings.ToLower(field), term) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func (l listLimit) matchFields(posting mail.Posting) []string {
	subject := posting.Name
	if subject == "" {
		subject = posting.Summary
	}
	if subject == "" {
		subject = posting.Creator.Name
	}
	senders := []string{posting.AlternativeSenderName, posting.Creator.Name, posting.Creator.EmailAddress}
	labels := make([]string, 0, len(posting.Folders))
	for _, folder := range posting.Folders {
		labels = append(labels, folder.Name)
	}
	collections := make([]string, 0, len(posting.Collections))
	for _, collection := range posting.Collections {
		collections = append(collections, collection.Name)
	}

	switch l.field {
	case listLimitSender:
		return senders
	case listLimitSummary:
		return []string{posting.Summary}
	case listLimitDate:
		return []string{formatDisplayDate(posting.CreatedAt)}
	case listLimitLabels:
		return labels
	case listLimitCollections:
		return collections
	case listLimitAll:
		all := []string{subject, posting.Summary, formatDisplayDate(posting.CreatedAt)}
		all = append(all, senders...)
		all = append(all, labels...)
		return append(all, collections...)
	default:
		return []string{subject}
	}
}

func cycleListLimitField(field listLimitField, delta int) listLimitField {
	index := 0
	for i, candidate := range listLimitFields {
		if candidate == field {
			index = i
			break
		}
	}
	index = (index + delta) % len(listLimitFields)
	if index < 0 {
		index += len(listLimitFields)
	}
	return listLimitFields[index]
}

// listStateKey separates boxes, labels and collections even when HEY gives them the same
// numeric ID. Search results use the query instead of a source identity.
type listStateKey struct {
	kind   mail.Kind
	id     int64
	search bool
	query  string
}

type listViewState struct {
	limit          listLimit
	cursorPosting  int64
	cursorPosition int
}

func sourceListStateKey(source mail.Source) listStateKey {
	return listStateKey{kind: source.Kind, id: source.ID}
}

func searchListStateKey(query string) listStateKey {
	return listStateKey{search: true, query: query}
}

func (v *mailView) currentListAndStateKey() (*contentList, listStateKey, bool) {
	if v.searchActive {
		return &v.searchList, searchListStateKey(v.searchQuery), true
	}
	if source := v.currentSource(); source != nil {
		return &v.postingList, sourceListStateKey(*source), true
	}
	return nil, listStateKey{}, false
}

func (v *mailView) listState(key listStateKey) listViewState {
	if v.listStates == nil {
		return listViewState{}
	}
	return v.listStates[key]
}

func (v *mailView) rememberListState(key listStateKey, state listViewState) {
	if v.listStates == nil {
		v.listStates = make(map[listStateKey]listViewState)
	}
	v.listStates[key] = state
}

func (v *mailView) saveCurrentListState() {
	list, key, ok := v.currentListAndStateKey()
	if !ok {
		return
	}
	state := v.listState(key)
	state.limit = list.limit
	if len(list.postings) > 0 {
		state.cursorPosition = list.cursor
		state.cursorPosting = 0
		if posting := list.selectedPosting(); posting != nil {
			state.cursorPosting = posting.ID
		}
	}
	v.rememberListState(key, state)
}

func (v *mailView) replaceListFromState(list *contentList, key listStateKey, postings []mail.Posting) {
	state := v.listState(key)
	list.setLimit(state.limit)
	list.setPostings(postings)
	list.restoreCursor(state.cursorPosting, state.cursorPosition)
}

func (v *mailView) resetListForState(list *contentList, key listStateKey) {
	list.limit = v.listState(key).limit.normalized()
	list.setPostings(nil)
}

func (v *mailView) setCurrentLimit(limit listLimit) {
	list, key, ok := v.currentListAndStateKey()
	if !ok {
		return
	}
	limit = limit.normalized()
	list.setLimit(limit)
	state := v.listState(key)
	state.limit = limit
	state.cursorPosition = list.cursor
	if posting := list.selectedPosting(); posting != nil {
		state.cursorPosting = posting.ID
	} else {
		state.cursorPosting = 0
	}
	v.rememberListState(key, state)
}

func (v *mailView) listLimitOpen() bool {
	return modalOf[*listLimitForm](v) != nil
}

func (v *mailView) openListLimit() tea.Cmd {
	list, _, ok := v.currentListAndStateKey()
	if !ok {
		return nil
	}
	form := newListLimitForm(list.limit)
	v.openModal(form)
	return form.init()
}

// listLimitForm edits the visible projection in place. It uses the same bottom command
// line as indexed jumps so the list being narrowed never disappears or shifts.
type listLimitForm struct {
	field listLimitField
	input textinput.Model
}

func newListLimitForm(limit listLimit) *listLimitForm {
	limit = limit.normalized()
	if !limit.active() {
		limit = listLimit{field: listLimitSubject}
	}
	input := textinput.New()
	input.Prompt = ""
	input.Placeholder = "words"
	input.SetValue(limit.query)
	input.CursorEnd()
	return &listLimitForm{field: limit.field, input: input}
}

func (f *listLimitForm) init() tea.Cmd {
	return f.input.Focus()
}

func (f *listLimitForm) resize(width, _ int) {
	prefix := "Limit " + string(f.field) + ": "
	f.input.SetWidth(max(width-lipgloss.Width(prefix), 1))
}

func (f *listLimitForm) handleKey(view *mailView, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if msg.Key().Code == tea.KeyEscape {
		view.setCurrentLimit(listLimit{})
		return nil, false
	}
	switch view.vc.keys.Action(tuikeymap.ContextMailLimitForm, msg.String()) {
	case tuikeymap.ActionMailLimitApply:
		query := strings.TrimSpace(f.input.Value())
		if query == "" {
			view.setCurrentLimit(listLimit{})
		} else {
			view.setCurrentLimit(listLimit{field: f.field, query: query})
		}
		return nil, false
	case tuikeymap.ActionMailLimitNextField:
		f.field = cycleListLimitField(f.field, 1)
		view.setCurrentLimit(listLimit{field: f.field, query: f.input.Value()})
		return nil, true
	case tuikeymap.ActionMailLimitPreviousField:
		f.field = cycleListLimitField(f.field, -1)
		view.setCurrentLimit(listLimit{field: f.field, query: f.input.Value()})
		return nil, true
	}

	cmd := f.update(msg)
	view.setCurrentLimit(listLimit{field: f.field, query: f.input.Value()})
	return cmd, true
}

func (f *listLimitForm) handleMsg(msg tea.Msg) (tea.Cmd, bool) {
	return f.update(msg), true
}

func (f *listLimitForm) update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	f.input, cmd = f.input.Update(msg)
	return cmd
}

func (f *listLimitForm) draw(view *mailView) string {
	return view.listScreenView()
}

func (f *listLimitForm) commandLine(width int, updatesWaiting bool) string {
	prefix := styleMuted.Render("Limit " + string(f.field) + ": ")
	suffix := ""
	if updatesWaiting {
		suffix = styleMuted.Render(" · updates waiting")
	}
	input := f.input
	input.SetWidth(max(width-lipgloss.Width(prefix)-lipgloss.Width(suffix), 1))
	return prefix + input.View() + suffix
}

func (f *listLimitForm) helpBindings(view *mailView) []helpBinding {
	bindings := resolvedHelpBindings(view.vc.keys,
		tuikeymap.ActionMailLimitNextField,
		tuikeymap.ActionMailLimitPreviousField,
		tuikeymap.ActionMailLimitApply,
	)
	return append(bindings, helpBinding{"esc", "clear"})
}

func (f *listLimitForm) restyle(styles) {}
