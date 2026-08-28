package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/basecamp/hey-cli/internal/tuikeymap"
)

const maxJumpPages = 10

type messageThreadID struct {
	topicID int64
	entryID int64
}

func parseMessageThreadID(value string) (messageThreadID, error) {
	topic, entry, found := strings.Cut(strings.TrimSpace(value), "-")
	if !found || topic == "" || entry == "" || strings.Contains(entry, "-") {
		return messageThreadID{}, fmt.Errorf("invalid thread ID %q", value)
	}
	topicID, topicErr := strconv.ParseInt(topic, 10, 64)
	entryID, entryErr := strconv.ParseInt(entry, 10, 64)
	if topicErr != nil || entryErr != nil || topicID <= 0 || entryID <= 0 {
		return messageThreadID{}, fmt.Errorf("invalid thread ID %q", value)
	}
	return messageThreadID{topicID: topicID, entryID: entryID}, nil
}

func (id messageThreadID) String() string {
	return strconv.FormatInt(id.topicID, 10) + "-" + strconv.FormatInt(id.entryID, 10)
}

// listJump is the bounded sequence of page-below reads for one submitted index. Search
// results number those pages while every other mail source cursors them, so search records
// which lane and continuation value the jump owns.
type listJump struct {
	active bool
	search bool
	target int
	pages  int
	ctx    context.Context
	cancel context.CancelFunc
}

func (j *listJump) stop() {
	if j.cancel != nil {
		j.cancel()
	}
	*j = listJump{}
}

func (v *mailView) openListJump() tea.Cmd {
	form := newListJumpForm()
	v.openModal(form)
	return form.init()
}

func (v *mailView) listJumpOpen() bool {
	return modalOf[*listJumpForm](v) != nil
}

// startJump lands immediately when it can. An unloaded target adopts a page already on
// its way, or starts one in the page-below lane with a context Escape can cancel.
func (v *mailView) startJump(target int) tea.Cmd {
	v.jumpStatus = ""
	v.jumpStatusTarget = 0
	search := v.searchActive
	list := v.listForJump(search)
	if target <= list.visibleCount() {
		list.moveToVisible(target - 1)
		return nil
	}
	if !v.listHasMore(search) {
		v.landJumpAtEnd(list)
		return nil
	}

	ctx, cancel := context.WithCancel(v.vc.ctx)
	v.jump = listJump{active: true, search: search, target: target, ctx: ctx, cancel: cancel}
	if v.listLoadingMore(search) {
		v.adoptPageForJump(search)
		return nil
	}
	return v.loadOneJumpPage()
}

// continueJump is called after each page arrives. True end wins over the cap when the
// tenth page is also the last, and availability wins over both: a target on that page is
// the answer the reader asked for.
func (v *mailView) continueJump() tea.Cmd {
	if !v.jump.active {
		return nil
	}
	list := v.listForJump(v.jump.search)
	target := v.jump.target
	switch {
	case target <= list.visibleCount():
		list.moveToVisible(target - 1)
		v.jump.stop()
		return nil
	case !v.listHasMore(v.jump.search):
		v.landJumpAtEnd(list)
		v.jump.stop()
		return nil
	case v.jump.pages >= maxJumpPages:
		loaded := list.visibleCount()
		list.moveToBottom()
		v.notice = "Jump stopped after loading 10 pages · " + strconv.Itoa(loaded) + "/" + strconv.Itoa(target)
		v.jumpStatus = "jump stopped after 10 pages"
		v.jumpStatusTarget = target
		v.jump.stop()
		return nil
	default:
		return v.loadOneJumpPage()
	}
}

func (v *mailView) loadOneJumpPage() tea.Cmd {
	if v.jump.search {
		return v.loadOneMoreSearchResults(moreRequestJump)
	}
	return v.loadOneMorePostings(moreRequestJump)
}

func (v *mailView) landJumpAtEnd(list *contentList) {
	list.moveToBottom()
	v.notice = "End of list · " + strconv.Itoa(list.visibleCount()) + " messages"
}

func (v *mailView) failJump(err error) {
	v.jump.stop()
	v.noteFailure("Could not continue jump", err)
}

// cancelJump invalidates the page-below request ID as well as canceling its context. A
// response already queued by Bubble Tea is therefore stale even if cancellation lost the
// race with the HTTP response.
func (v *mailView) cancelJump() {
	if !v.jump.active {
		return
	}
	search := v.jump.search
	v.jump.stop()
	if search {
		v.stopMoreSearchRequest()
		v.searchMoreID++
		v.searchLoadingMore = false
		v.searchMoreReason = moreRequestNone
		return
	}
	v.stopMorePostingsRequest()
	v.moreRequestID++
	v.postingPaging.loading = false
	v.moreReason = moreRequestNone
}

func (v *mailView) listForJump(search bool) *contentList {
	if search {
		return &v.searchList
	}
	return &v.postingList
}

func (v *mailView) listHasMore(search bool) bool {
	if search {
		return v.searchNextPage != 0
	}
	return v.postingPaging.hasMore()
}

func (v *mailView) listLoadingMore(search bool) bool {
	if search {
		return v.searchLoadingMore
	}
	return v.postingPaging.loading
}

func (v *mailView) adoptPageForJump(search bool) {
	if search {
		v.searchMoreReason = moreRequestJump
	} else {
		v.moreReason = moreRequestJump
	}
}

type listJumpMode int

const (
	listJumpByIndex listJumpMode = iota
	listJumpByThreadID
)

// listJumpForm is a small application modal. Escape remains hardwired; application
// actions switch the destination and submit, while Bubbles owns ordinary editing.
type listJumpForm struct {
	input  textinput.Model
	mode   listJumpMode
	status string
}

func newListJumpForm() *listJumpForm {
	input := textinput.New()
	input.Prompt = ""
	input.Placeholder = "Message number"
	input.CharLimit = 41
	return &listJumpForm{input: input}
}

func (f *listJumpForm) init() tea.Cmd {
	return f.input.Focus()
}

func (f *listJumpForm) resize(width, _ int) {
	f.input.SetWidth(max(width-lipgloss.Width(f.prefix()), 1))
}

func (f *listJumpForm) handleKey(view *mailView, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if msg.Key().Code == tea.KeyEscape {
		return nil, false
	}
	switch view.vc.keys.Action(tuikeymap.ContextMailJumpForm, msg.String()) {
	case tuikeymap.ActionMailJumpNextMode:
		f.nextMode()
		return nil, true
	case tuikeymap.ActionMailJumpSubmit:
		if f.mode == listJumpByThreadID {
			threadID, err := parseMessageThreadID(f.input.Value())
			if err != nil {
				f.status = "Enter a thread ID like 12345-6"
				return nil, true
			}
			return view.requestThreadID(threadID), false
		}
		target, err := strconv.Atoi(f.input.Value())
		if err != nil || target <= 0 {
			f.status = "Enter a positive message number"
			return nil, true
		}
		return view.startJump(target), false
	}
	return f.update(msg), true
}

func (f *listJumpForm) nextMode() {
	if f.mode == listJumpByIndex {
		f.mode = listJumpByThreadID
		f.input.Placeholder = "12345-6"
	} else {
		f.mode = listJumpByIndex
		f.input.Placeholder = "Message number"
	}
	f.input.SetValue("")
	f.status = ""
}

func (f *listJumpForm) handleMsg(msg tea.Msg) (tea.Cmd, bool) {
	return f.update(msg), true
}

func (f *listJumpForm) update(msg tea.Msg) tea.Cmd {
	before := f.input.Value()
	var cmd tea.Cmd
	f.input, cmd = f.input.Update(msg)
	value := f.input.Value()
	valid := value == "" || isDecimal(value)
	problem := "decimal digits only"
	if f.mode == listJumpByThreadID {
		valid = validThreadIDPrefix(value)
		problem = "thread IDs use digits and one hyphen"
	}
	if !valid {
		f.input.SetValue(before)
		f.status = problem
	} else {
		f.status = ""
	}
	return cmd
}

func isDecimal(value string) bool {
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func validThreadIDPrefix(value string) bool {
	if value == "" {
		return true
	}
	hyphen := false
	for index, r := range value {
		switch {
		case r >= '0' && r <= '9':
		case r == '-' && index > 0 && !hyphen:
			hyphen = true
		default:
			return false
		}
	}
	return true
}

func (f *listJumpForm) helpBindings(view *mailView) []helpBinding {
	bindings := resolvedHelpBindings(view.vc.keys, tuikeymap.ActionMailJumpNextMode, tuikeymap.ActionMailJumpSubmit)
	return append(bindings, helpBinding{"esc", "cancel"})
}

func (f *listJumpForm) restyle(styles) {}

func (f *listJumpForm) draw(view *mailView) string {
	return view.listScreenView()
}

// statusLine is the command line at the bottom of the unchanged mail list, the way Mutt
// and Vim keep the text being acted on in sight while accepting a destination.
func (f *listJumpForm) statusLine(width int, updatesWaiting bool) string {
	prefix := styleMuted.Render(f.prefix())
	var suffixes []string
	if f.status != "" {
		suffixes = append(suffixes, lipgloss.NewStyle().Foreground(colorError).Render(f.status))
	}
	if updatesWaiting {
		suffixes = append(suffixes, styleMuted.Render("updates waiting"))
	}
	suffix := ""
	if len(suffixes) > 0 {
		suffix = styleMuted.Render(" · ") + strings.Join(suffixes, styleMuted.Render(" · "))
	}

	input := f.input
	input.SetWidth(max(width-lipgloss.Width(prefix)-lipgloss.Width(suffix), 1))
	return prefix + input.View() + suffix
}

func (f *listJumpForm) prefix() string {
	if f.mode == listJumpByThreadID {
		return "Thread ID: "
	}
	return "Jump to: "
}
