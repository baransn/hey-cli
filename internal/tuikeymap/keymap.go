// Package tuikeymap defines the configurable application actions used by the TUI.
// Text editing, Escape, and Ctrl+C deliberately remain owned by the input widgets and
// application shell rather than this map.
package tuikeymap

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Context string

const (
	ContextGlobal                   Context = "global"
	ContextSectionNav               Context = "navigation.section"
	ContextSubnav                   Context = "navigation.subnav"
	ContextMailNav                  Context = "mail.navigation"
	ContextMailList                 Context = "mail.list"
	ContextMailReader               Context = "mail.reader"
	ContextContactsList             Context = "contacts.list"
	ContextContactsDetail           Context = "contacts.detail"
	ContextScreenerList             Context = "screener.list"
	ContextScreenerConfirm          Context = "screener.confirm"
	ContextAccountPicker            Context = "account_picker"
	ContextCalendar                 Context = "calendar"
	ContextJournal                  Context = "journal"
	ContextMailMovePicker           Context = "mail.move_picker"
	ContextMailLabelPicker          Context = "mail.label_picker"
	ContextMailCollectionPicker     Context = "mail.collection_picker"
	ContextMailCollectionMembership Context = "mail.collection_membership"
	ContextMailLabelFilter          Context = "mail.label_filter"
	ContextMailLabelMembership      Context = "mail.label_membership"
	ContextMailLabelCreate          Context = "mail.label_create"
	ContextMailCoverPicker          Context = "mail.cover_picker"
	ContextMailCompose              Context = "mail.compose"
	ContextMailBulkReplyPreview     Context = "mail.bulk_reply.preview"
	ContextMailBulkReplyCompose     Context = "mail.bulk_reply.compose"
	ContextMailSearchForm           Context = "mail.search_form"
	ContextMailReaderSearchForm     Context = "mail.reader_search_form"
	ContextMailLimitForm            Context = "mail.limit_form"
	ContextMailJumpForm             Context = "mail.jump_form"
	ContextContactsForm             Context = "contacts.form"
	ContextContactsNoteForm         Context = "contacts.note_form"
	ContextCalendarHabitForm        Context = "calendar.habit_form"
	ContextTimeCategories           Context = "calendar.time_categories"
	ContextTimeCategoryForm         Context = "calendar.time_category_form"
)

const (
	ActionBack          = "app.back"
	ActionFocusNext     = "app.focus_next"
	ActionFocusPrevious = "app.focus_previous"
	ActionOpenAccount   = "app.open_account"

	ActionSectionPrevious = "navigation.section.previous"
	ActionSectionNext     = "navigation.section.next"
	ActionSectionMail     = "navigation.section.mail"
	ActionSectionContacts = "navigation.section.contacts"
	ActionSectionCalendar = "navigation.section.calendar"
	ActionSectionJournal  = "navigation.section.journal"
	ActionSubnavPrevious  = "navigation.subnav.previous"
	ActionSubnavNext      = "navigation.subnav.next"

	ActionMailScreener             = "mail.open_screener"
	ActionMailBoxImbox             = "mail.navigation.imbox"
	ActionMailBoxFeed              = "mail.navigation.feed"
	ActionMailBoxPaperTrail        = "mail.navigation.paper_trail"
	ActionMailBoxReplyLater        = "mail.navigation.reply_later"
	ActionMailBoxSetAside          = "mail.navigation.set_aside"
	ActionMailBoxBubbleUp          = "mail.navigation.bubble_up"
	ActionMailPreviouslySeen       = "mail.navigation.previously_seen"
	ActionMailLabels               = "mail.navigation.labels"
	ActionMailCollections          = "mail.navigation.collections"
	ActionMailListNext             = "mail.list.next"
	ActionMailListPrevious         = "mail.list.previous"
	ActionMailListPageDown         = "mail.list.page_down"
	ActionMailListPageUp           = "mail.list.page_up"
	ActionMailListHalfPageDown     = "mail.list.half_page_down"
	ActionMailListHalfPageUp       = "mail.list.half_page_up"
	ActionMailListGotoTop          = "mail.list.goto_top"
	ActionMailListGotoLoadedBottom = "mail.list.goto_loaded_bottom"
	ActionMailListJump             = "mail.list.jump"
	ActionMailListLimit            = "mail.list.limit"
	ActionMailListClearLimit       = "mail.list.clear_limit"
	ActionMailListSelectAll        = "mail.list.select_all"
	ActionMailListOpen             = "mail.list.open"
	ActionMailListSearch           = "mail.list.search"
	ActionMailListCompose          = "mail.list.compose"
	ActionMailListSelect           = "mail.list.select"
	ActionMailListBulkReply        = "mail.list.bulk_reply"
	ActionMailListReply            = "mail.list.reply"
	ActionMailListForward          = "mail.list.forward"
	ActionMailListMove             = "mail.list.move"
	ActionMailListLabels           = "mail.list.labels"
	ActionMailListCollections      = "mail.list.collections"
	ActionMailListSeen             = "mail.list.mark_seen"
	ActionMailListUnseen           = "mail.list.mark_unseen"
	ActionMailListImbox            = "mail.list.imbox"
	ActionMailListReplyLater       = "mail.list.reply_later"
	ActionMailListSetAside         = "mail.list.set_aside"
	ActionMailListFeed             = "mail.list.feed"
	ActionMailListPaperTrail       = "mail.list.paper_trail"
	ActionMailListTrash            = "mail.list.trash"
	ActionMailListSpam             = "mail.list.spam"
	ActionMailListIgnore           = "mail.list.ignore"
	ActionMailListUnignore         = "mail.list.stop_ignoring"
	ActionMailListReload           = "mail.list.reload"
	ActionMailListPeekCover        = "mail.list.peek_cover"
	ActionMailListCoverArt         = "mail.list.cover_art"
	ActionMailListUndo             = "mail.list.undo_bulk_reply"

	ActionMailReaderLineDown           = "mail.reader.line_down"
	ActionMailReaderLineUp             = "mail.reader.line_up"
	ActionMailReaderPageDown           = "mail.reader.page_down"
	ActionMailReaderPageUp             = "mail.reader.page_up"
	ActionMailReaderHalfPageDown       = "mail.reader.half_page_down"
	ActionMailReaderHalfPageUp         = "mail.reader.half_page_up"
	ActionMailReaderGotoTop            = "mail.reader.goto_top"
	ActionMailReaderGotoBottom         = "mail.reader.goto_bottom"
	ActionMailReaderSearch             = "mail.reader.search"
	ActionMailReaderSearchNext         = "mail.reader.search_next"
	ActionMailReaderSearchPrevious     = "mail.reader.search_previous"
	ActionMailReaderLeft               = "mail.reader.left"
	ActionMailReaderRight              = "mail.reader.right"
	ActionMailReaderReply              = "mail.reader.reply"
	ActionMailReaderForward            = "mail.reader.forward"
	ActionMailReaderLabels             = "mail.reader.labels"
	ActionMailReaderSetAside           = "mail.reader.set_aside"
	ActionMailReaderPaperTrail         = "mail.reader.paper_trail"
	ActionMailReaderMarkUnseen         = "mail.reader.mark_unseen"
	ActionMailReaderPreviousAttachment = "mail.reader.previous_attachment"
	ActionMailReaderNextAttachment     = "mail.reader.next_attachment"
	ActionMailReaderSaveAttachment     = "mail.reader.save_attachment"
	ActionMailReaderOpenAttachment     = "mail.reader.open_attachment"

	ActionContactsListNext             = "contacts.list.next"
	ActionContactsListPrevious         = "contacts.list.previous"
	ActionContactsListPageDown         = "contacts.list.page_down"
	ActionContactsListPageUp           = "contacts.list.page_up"
	ActionContactsListHalfPageDown     = "contacts.list.half_page_down"
	ActionContactsListHalfPageUp       = "contacts.list.half_page_up"
	ActionContactsListGotoTop          = "contacts.list.goto_top"
	ActionContactsListGotoLoadedBottom = "contacts.list.goto_loaded_bottom"
	ActionContactsListOpen             = "contacts.list.open"
	ActionContactsListAdd              = "contacts.list.add"
	ActionContactsListReload           = "contacts.list.reload"
	ActionContactsListReveal           = "contacts.list.show_again"
	ActionContactsDetailEdit           = "contacts.detail.edit"
	ActionContactsDetailNote           = "contacts.detail.edit_note"
	ActionContactsDetailHide           = "contacts.detail.hide"
	ActionContactsDetailDeleteNote     = "contacts.detail.delete_note"
	ActionContactsDetailLineDown       = "contacts.detail.line_down"
	ActionContactsDetailLineUp         = "contacts.detail.line_up"
	ActionContactsDetailPageDown       = "contacts.detail.page_down"
	ActionContactsDetailPageUp         = "contacts.detail.page_up"
	ActionContactsDetailHalfPageDown   = "contacts.detail.half_page_down"
	ActionContactsDetailHalfPageUp     = "contacts.detail.half_page_up"
	ActionContactsDetailGotoTop        = "contacts.detail.goto_top"
	ActionContactsDetailGotoBottom     = "contacts.detail.goto_bottom"
	ActionContactsDetailLeft           = "contacts.detail.left"
	ActionContactsDetailRight          = "contacts.detail.right"

	ActionScreenerNext             = "screener.next"
	ActionScreenerPrevious         = "screener.previous"
	ActionScreenerPageDown         = "screener.page_down"
	ActionScreenerPageUp           = "screener.page_up"
	ActionScreenerHalfPageDown     = "screener.half_page_down"
	ActionScreenerHalfPageUp       = "screener.half_page_up"
	ActionScreenerGotoTop          = "screener.goto_top"
	ActionScreenerGotoLoadedBottom = "screener.goto_loaded_bottom"
	ActionScreenerSwitchTab        = "screener.switch_tab"
	ActionScreenerScreenIn         = "screener.screen_in"
	ActionScreenerScreenOut        = "screener.screen_out"
	ActionScreenerClear            = "screener.clear_all"
	ActionScreenerClose            = "screener.close"
	ActionScreenerConfirmClear     = "screener.confirm_clear"
	ActionScreenerCancelClear      = "screener.cancel_clear"

	ActionAccountPickerNext     = "account_picker.next"
	ActionAccountPickerPrevious = "account_picker.previous"
	ActionAccountPickerSelect   = "account_picker.select"

	ActionCalendarLineDown       = "calendar.line_down"
	ActionCalendarLineUp         = "calendar.line_up"
	ActionCalendarPageDown       = "calendar.page_down"
	ActionCalendarPageUp         = "calendar.page_up"
	ActionCalendarHalfPageDown   = "calendar.half_page_down"
	ActionCalendarHalfPageUp     = "calendar.half_page_up"
	ActionCalendarGotoTop        = "calendar.goto_top"
	ActionCalendarGotoBottom     = "calendar.goto_bottom"
	ActionCalendarLeft           = "calendar.left"
	ActionCalendarRight          = "calendar.right"
	ActionCalendarNextView       = "calendar.next_view"
	ActionCalendarTimeCategories = "calendar.time_categories"
	ActionCalendarHabitAdd       = "calendar.habit.add"
	ActionCalendarHabitPrevious  = "calendar.habit.previous"
	ActionCalendarHabitNext      = "calendar.habit.next"
	ActionCalendarHabitEdit      = "calendar.habit.edit"
	ActionCalendarHabitDelete    = "calendar.habit.delete"

	ActionJournalLineDown     = "journal.line_down"
	ActionJournalLineUp       = "journal.line_up"
	ActionJournalPageDown     = "journal.page_down"
	ActionJournalPageUp       = "journal.page_up"
	ActionJournalHalfPageDown = "journal.half_page_down"
	ActionJournalHalfPageUp   = "journal.half_page_up"
	ActionJournalGotoTop      = "journal.goto_top"
	ActionJournalGotoBottom   = "journal.goto_bottom"
	ActionJournalLeft         = "journal.left"
	ActionJournalRight        = "journal.right"

	ActionMailMovePickerNext               = "mail.move_picker.next"
	ActionMailMovePickerPrevious           = "mail.move_picker.previous"
	ActionMailMovePickerChoose             = "mail.move_picker.choose"
	ActionMailLabelPickerNext              = "mail.label_picker.next"
	ActionMailLabelPickerPrevious          = "mail.label_picker.previous"
	ActionMailLabelPickerOpen              = "mail.label_picker.open"
	ActionMailCollectionPickerNext         = "mail.collection_picker.next"
	ActionMailCollectionPickerPrevious     = "mail.collection_picker.previous"
	ActionMailCollectionPickerOpen         = "mail.collection_picker.open"
	ActionMailCollectionMembershipNext     = "mail.collection_membership.next"
	ActionMailCollectionMembershipPrevious = "mail.collection_membership.previous"
	ActionMailCollectionMembershipToggle   = "mail.collection_membership.toggle"
	ActionMailLabelMembershipNext          = "mail.label_membership.next"
	ActionMailLabelMembershipPrevious      = "mail.label_membership.previous"
	ActionMailLabelMembershipStage         = "mail.label_membership.stage"
	ActionMailLabelMembershipSave          = "mail.label_membership.save"
	ActionMailLabelMembershipFocusChoices  = "mail.label_membership.focus_choices"
	ActionMailLabelMembershipFocusFilter   = "mail.label_membership.focus_filter"
	ActionMailLabelCreateSave              = "mail.label_create.save"
	ActionMailCoverPickerNext              = "mail.cover_picker.next"
	ActionMailCoverPickerPrevious          = "mail.cover_picker.previous"
	ActionMailCoverPickerChoose            = "mail.cover_picker.choose"
	ActionMailComposeNextField             = "mail.compose.next_field"
	ActionMailComposePreviousField         = "mail.compose.previous_field"
	ActionMailComposeSnippets              = "mail.compose.snippets"
	ActionMailComposeSend                  = "mail.compose.send"
	ActionMailBulkReplyPreviewLineDown     = "mail.bulk_reply.preview.line_down"
	ActionMailBulkReplyPreviewLineUp       = "mail.bulk_reply.preview.line_up"
	ActionMailBulkReplyPreviewPageDown     = "mail.bulk_reply.preview.page_down"
	ActionMailBulkReplyPreviewPageUp       = "mail.bulk_reply.preview.page_up"
	ActionMailBulkReplyPreviewHalfPageDown = "mail.bulk_reply.preview.half_page_down"
	ActionMailBulkReplyPreviewHalfPageUp   = "mail.bulk_reply.preview.half_page_up"
	ActionMailBulkReplyPreviewGotoTop      = "mail.bulk_reply.preview.goto_top"
	ActionMailBulkReplyPreviewGotoBottom   = "mail.bulk_reply.preview.goto_bottom"
	ActionMailBulkReplyPreviewLeft         = "mail.bulk_reply.preview.left"
	ActionMailBulkReplyPreviewRight        = "mail.bulk_reply.preview.right"
	ActionMailBulkReplyPreviewWrite        = "mail.bulk_reply.preview.write"
	ActionMailBulkReplySend                = "mail.bulk_reply.compose.send"
	ActionMailSearchSubmit                 = "mail.search_form.submit"
	ActionMailReaderSearchSubmit           = "mail.reader_search_form.submit"
	ActionMailLimitNextField               = "mail.limit_form.next_field"
	ActionMailLimitPreviousField           = "mail.limit_form.previous_field"
	ActionMailLimitApply                   = "mail.limit_form.apply"
	ActionMailJumpSubmit                   = "mail.jump_form.submit"

	ActionContactsFormNextField          = "contacts.form.next_field"
	ActionContactsFormPreviousField      = "contacts.form.previous_field"
	ActionContactsFormSave               = "contacts.form.save"
	ActionContactsNoteFormSave           = "contacts.note_form.save"
	ActionCalendarHabitFormNextField     = "calendar.habit_form.next_field"
	ActionCalendarHabitFormPreviousField = "calendar.habit_form.previous_field"
	ActionCalendarHabitFormSave          = "calendar.habit_form.save"
	ActionTimeCategoriesNext             = "calendar.time_categories.next"
	ActionTimeCategoriesPrevious         = "calendar.time_categories.previous"
	ActionTimeCategoriesCreate           = "calendar.time_categories.create"
	ActionTimeCategoriesRename           = "calendar.time_categories.rename"
	ActionTimeCategoriesDelete           = "calendar.time_categories.delete"
	ActionTimeCategoriesClose            = "calendar.time_categories.close"
	ActionTimeCategoryFormSave           = "calendar.time_category_form.save"
)

type Action struct {
	Name        string   `json:"name"`
	Context     Context  `json:"context"`
	Description string   `json:"description"`
	Defaults    []string `json:"defaults"`
	Required    bool     `json:"required,omitempty"`
}

var actions = []Action{
	{Name: ActionBack, Context: ContextGlobal, Description: "back", Defaults: []string{"q"}},
	{Name: ActionFocusNext, Context: ContextGlobal, Description: "next focus row", Defaults: []string{"tab"}},
	{Name: ActionFocusPrevious, Context: ContextGlobal, Description: "previous focus row", Defaults: []string{"shift+tab"}},
	{Name: ActionOpenAccount, Context: ContextGlobal, Description: "mail account", Defaults: []string{"ctrl+a"}},

	{Name: ActionSectionPrevious, Context: ContextSectionNav, Description: "previous section", Defaults: []string{"left"}},
	{Name: ActionSectionNext, Context: ContextSectionNav, Description: "next section", Defaults: []string{"right"}},
	{Name: ActionSectionMail, Context: ContextGlobal, Description: "Mail section", Defaults: []string{"M"}},
	{Name: ActionSectionContacts, Context: ContextGlobal, Description: "Contacts section", Defaults: []string{"O"}},
	{Name: ActionSectionCalendar, Context: ContextGlobal, Description: "Calendar section", Defaults: []string{"C"}},
	{Name: ActionSectionJournal, Context: ContextGlobal, Description: "Journal section", Defaults: []string{"J"}},
	{Name: ActionSubnavPrevious, Context: ContextSubnav, Description: "previous navigation item", Defaults: []string{"left"}},
	{Name: ActionSubnavNext, Context: ContextSubnav, Description: "next navigation item", Defaults: []string{"right"}},

	{Name: ActionMailScreener, Context: ContextMailNav, Description: "screener", Defaults: []string{"ctrl+s"}},
	{Name: ActionMailBoxImbox, Context: ContextMailNav, Description: "Imbox", Defaults: []string{"1"}},
	{Name: ActionMailBoxFeed, Context: ContextMailNav, Description: "The Feed", Defaults: []string{"2"}},
	{Name: ActionMailBoxPaperTrail, Context: ContextMailNav, Description: "Paper Trail", Defaults: []string{"3"}},
	{Name: ActionMailBoxReplyLater, Context: ContextMailNav, Description: "Reply Later", Defaults: []string{"4"}},
	{Name: ActionMailBoxSetAside, Context: ContextMailNav, Description: "Set Aside", Defaults: []string{"5"}},
	{Name: ActionMailBoxBubbleUp, Context: ContextMailNav, Description: "Bubble Up", Defaults: []string{"6"}},
	{Name: ActionMailPreviouslySeen, Context: ContextMailNav, Description: "Previously Seen", Defaults: []string{"9"}},
	{Name: ActionMailLabels, Context: ContextMailNav, Description: "labels", Defaults: []string{"7"}},
	{Name: ActionMailCollections, Context: ContextMailNav, Description: "collections", Defaults: []string{"K"}},

	{Name: ActionMailListNext, Context: ContextMailList, Description: "next", Defaults: []string{"j", "down"}},
	{Name: ActionMailListPrevious, Context: ContextMailList, Description: "previous", Defaults: []string{"k", "up"}},
	{Name: ActionMailListPageDown, Context: ContextMailList, Description: "page down", Defaults: []string{"pgdown"}},
	{Name: ActionMailListPageUp, Context: ContextMailList, Description: "page up", Defaults: []string{"pgup"}},
	{Name: ActionMailListHalfPageDown, Context: ContextMailList, Description: "half page down", Defaults: []string{"ctrl+d"}},
	{Name: ActionMailListHalfPageUp, Context: ContextMailList, Description: "half page up", Defaults: []string{"ctrl+u"}},
	{Name: ActionMailListGotoTop, Context: ContextMailList, Description: "go to top", Defaults: []string{"g"}},
	{Name: ActionMailListGotoLoadedBottom, Context: ContextMailList, Description: "go to loaded bottom", Defaults: []string{"G"}},
	{Name: ActionMailListJump, Context: ContextMailList, Description: "jump to index", Defaults: []string{";"}},
	{Name: ActionMailListLimit, Context: ContextMailList, Description: "limit loaded mail", Defaults: []string{"l"}},
	{Name: ActionMailListClearLimit, Context: ContextMailList, Description: "clear limit", Defaults: []string{}},
	{Name: ActionMailListSelectAll, Context: ContextMailList, Description: "select all limited mail", Defaults: []string{"L"}},
	{Name: ActionMailListOpen, Context: ContextMailList, Description: "open", Defaults: []string{"enter"}},
	{Name: ActionMailListSearch, Context: ContextMailList, Description: "search", Defaults: []string{"/"}},
	{Name: ActionMailListCompose, Context: ContextMailList, Description: "compose", Defaults: []string{"c"}},
	{Name: ActionMailListSelect, Context: ContextMailList, Description: "select", Defaults: []string{"space"}},
	{Name: ActionMailListBulkReply, Context: ContextMailList, Description: "bulk reply", Defaults: []string{"b", "ctrl+b"}},
	{Name: ActionMailListReply, Context: ContextMailList, Description: "reply", Defaults: []string{"r"}},
	{Name: ActionMailListForward, Context: ContextMailList, Description: "forward", Defaults: []string{"f"}},
	{Name: ActionMailListMove, Context: ContextMailList, Description: "move", Defaults: []string{"m"}},
	{Name: ActionMailListLabels, Context: ContextMailList, Description: "labels", Defaults: []string{"y"}},
	{Name: ActionMailListCollections, Context: ContextMailList, Description: "collections", Defaults: []string{"Y"}},
	{Name: ActionMailListSeen, Context: ContextMailList, Description: "seen", Defaults: []string{"e"}},
	{Name: ActionMailListUnseen, Context: ContextMailList, Description: "unseen", Defaults: []string{"u"}},
	{Name: ActionMailListImbox, Context: ContextMailList, Description: "imbox", Defaults: []string{"i"}},
	{Name: ActionMailListReplyLater, Context: ContextMailList, Description: "reply later", Defaults: []string{"R"}, Required: true},
	{Name: ActionMailListSetAside, Context: ContextMailList, Description: "set aside", Defaults: []string{"a"}},
	{Name: ActionMailListFeed, Context: ContextMailList, Description: "feed", Defaults: []string{"d"}},
	{Name: ActionMailListPaperTrail, Context: ContextMailList, Description: "paper trail", Defaults: []string{"p"}},
	{Name: ActionMailListTrash, Context: ContextMailList, Description: "trash", Defaults: []string{"t"}},
	{Name: ActionMailListSpam, Context: ContextMailList, Description: "spam", Defaults: []string{"s"}},
	{Name: ActionMailListIgnore, Context: ContextMailList, Description: "ignore", Defaults: []string{"-"}},
	{Name: ActionMailListUnignore, Context: ContextMailList, Description: "stop ignoring", Defaults: []string{"+"}},
	{Name: ActionMailListReload, Context: ContextMailList, Description: "reload", Defaults: []string{"ctrl+r"}},
	{Name: ActionMailListPeekCover, Context: ContextMailList, Description: "peek under cover", Defaults: []string{"v"}},
	{Name: ActionMailListCoverArt, Context: ContextMailList, Description: "cover art", Defaults: []string{"ctrl+v"}},
	{Name: ActionMailListUndo, Context: ContextMailList, Description: "undo bulk reply", Defaults: []string{"U"}},

	{Name: ActionMailReaderLineDown, Context: ContextMailReader, Description: "line down", Defaults: []string{"down", "j"}},
	{Name: ActionMailReaderLineUp, Context: ContextMailReader, Description: "line up", Defaults: []string{"up", "k"}},
	{Name: ActionMailReaderPageDown, Context: ContextMailReader, Description: "page down", Defaults: []string{"space", "pgdown"}},
	{Name: ActionMailReaderPageUp, Context: ContextMailReader, Description: "page up", Defaults: []string{"b", "pgup"}},
	{Name: ActionMailReaderHalfPageDown, Context: ContextMailReader, Description: "half page down", Defaults: []string{"d", "ctrl+d"}},
	{Name: ActionMailReaderHalfPageUp, Context: ContextMailReader, Description: "half page up", Defaults: []string{"ctrl+u"}},
	{Name: ActionMailReaderGotoTop, Context: ContextMailReader, Description: "go to top", Defaults: []string{"g"}},
	{Name: ActionMailReaderGotoBottom, Context: ContextMailReader, Description: "go to bottom", Defaults: []string{"G"}},
	{Name: ActionMailReaderSearch, Context: ContextMailReader, Description: "search", Defaults: []string{"/"}},
	{Name: ActionMailReaderSearchNext, Context: ContextMailReader, Description: "next search match", Defaults: []string{"n"}},
	{Name: ActionMailReaderSearchPrevious, Context: ContextMailReader, Description: "previous search match", Defaults: []string{"N"}},
	{Name: ActionMailReaderLeft, Context: ContextMailReader, Description: "left", Defaults: []string{"left", "h"}},
	{Name: ActionMailReaderRight, Context: ContextMailReader, Description: "right", Defaults: []string{"right", "l"}},
	{Name: ActionMailReaderReply, Context: ContextMailReader, Description: "reply", Defaults: []string{"r"}},
	{Name: ActionMailReaderForward, Context: ContextMailReader, Description: "forward", Defaults: []string{"f"}},
	{Name: ActionMailReaderLabels, Context: ContextMailReader, Description: "labels", Defaults: []string{"y"}},
	{Name: ActionMailReaderSetAside, Context: ContextMailReader, Description: "set aside", Defaults: []string{"a"}},
	{Name: ActionMailReaderPaperTrail, Context: ContextMailReader, Description: "paper trail", Defaults: []string{"p"}},
	{Name: ActionMailReaderMarkUnseen, Context: ContextMailReader, Description: "mark unseen", Defaults: []string{"u"}},
	{Name: ActionMailReaderPreviousAttachment, Context: ContextMailReader, Description: "previous attachment", Defaults: []string{"["}},
	{Name: ActionMailReaderNextAttachment, Context: ContextMailReader, Description: "next attachment", Defaults: []string{"]"}},
	{Name: ActionMailReaderSaveAttachment, Context: ContextMailReader, Description: "save attachment", Defaults: []string{"s"}},
	{Name: ActionMailReaderOpenAttachment, Context: ContextMailReader, Description: "open attachment", Defaults: []string{"o"}},

	{Name: ActionContactsListNext, Context: ContextContactsList, Description: "next", Defaults: []string{"j", "down"}},
	{Name: ActionContactsListPrevious, Context: ContextContactsList, Description: "previous", Defaults: []string{"k", "up"}},
	{Name: ActionContactsListPageDown, Context: ContextContactsList, Description: "page down", Defaults: []string{"pgdown"}},
	{Name: ActionContactsListPageUp, Context: ContextContactsList, Description: "page up", Defaults: []string{"pgup"}},
	{Name: ActionContactsListHalfPageDown, Context: ContextContactsList, Description: "half page down", Defaults: []string{"ctrl+d"}},
	{Name: ActionContactsListHalfPageUp, Context: ContextContactsList, Description: "half page up", Defaults: []string{"ctrl+u"}},
	{Name: ActionContactsListGotoTop, Context: ContextContactsList, Description: "go to top", Defaults: []string{"g"}},
	{Name: ActionContactsListGotoLoadedBottom, Context: ContextContactsList, Description: "go to loaded bottom", Defaults: []string{"G"}},
	{Name: ActionContactsListOpen, Context: ContextContactsList, Description: "open", Defaults: []string{"enter"}},
	{Name: ActionContactsListAdd, Context: ContextContactsList, Description: "add", Defaults: []string{"a"}},
	{Name: ActionContactsListReload, Context: ContextContactsList, Description: "reload", Defaults: []string{"r"}},
	{Name: ActionContactsListReveal, Context: ContextContactsList, Description: "show again", Defaults: []string{"u"}},
	{Name: ActionContactsDetailEdit, Context: ContextContactsDetail, Description: "edit", Defaults: []string{"e"}},
	{Name: ActionContactsDetailNote, Context: ContextContactsDetail, Description: "edit note", Defaults: []string{"n"}},
	{Name: ActionContactsDetailHide, Context: ContextContactsDetail, Description: "hide", Defaults: []string{"h"}},
	{Name: ActionContactsDetailDeleteNote, Context: ContextContactsDetail, Description: "delete note", Defaults: []string{"x"}},
	{Name: ActionContactsDetailLineDown, Context: ContextContactsDetail, Description: "line down", Defaults: []string{"down", "j"}},
	{Name: ActionContactsDetailLineUp, Context: ContextContactsDetail, Description: "line up", Defaults: []string{"up", "k"}},
	{Name: ActionContactsDetailPageDown, Context: ContextContactsDetail, Description: "page down", Defaults: []string{"space", "f", "pgdown"}},
	{Name: ActionContactsDetailPageUp, Context: ContextContactsDetail, Description: "page up", Defaults: []string{"b", "pgup"}},
	{Name: ActionContactsDetailHalfPageDown, Context: ContextContactsDetail, Description: "half page down", Defaults: []string{"d", "ctrl+d"}},
	{Name: ActionContactsDetailHalfPageUp, Context: ContextContactsDetail, Description: "half page up", Defaults: []string{"u", "ctrl+u"}},
	{Name: ActionContactsDetailGotoTop, Context: ContextContactsDetail, Description: "go to top", Defaults: []string{"g"}},
	{Name: ActionContactsDetailGotoBottom, Context: ContextContactsDetail, Description: "go to bottom", Defaults: []string{"G"}},
	{Name: ActionContactsDetailLeft, Context: ContextContactsDetail, Description: "left", Defaults: []string{"left"}},
	{Name: ActionContactsDetailRight, Context: ContextContactsDetail, Description: "right", Defaults: []string{"right", "l"}},

	{Name: ActionScreenerNext, Context: ContextScreenerList, Description: "next", Defaults: []string{"j", "down"}},
	{Name: ActionScreenerPrevious, Context: ContextScreenerList, Description: "previous", Defaults: []string{"k", "up"}},
	{Name: ActionScreenerPageDown, Context: ContextScreenerList, Description: "page down", Defaults: []string{"pgdown"}},
	{Name: ActionScreenerPageUp, Context: ContextScreenerList, Description: "page up", Defaults: []string{"pgup"}},
	{Name: ActionScreenerHalfPageDown, Context: ContextScreenerList, Description: "half page down", Defaults: []string{"ctrl+d"}},
	{Name: ActionScreenerHalfPageUp, Context: ContextScreenerList, Description: "half page up", Defaults: []string{"ctrl+u"}},
	{Name: ActionScreenerGotoTop, Context: ContextScreenerList, Description: "go to top", Defaults: []string{"g"}},
	{Name: ActionScreenerGotoLoadedBottom, Context: ContextScreenerList, Description: "go to loaded bottom", Defaults: []string{"G"}},
	{Name: ActionScreenerSwitchTab, Context: ContextScreenerList, Description: "switch pane", Defaults: []string{"tab"}},
	{Name: ActionScreenerScreenIn, Context: ContextScreenerList, Description: "screen in", Defaults: []string{"y", "i"}},
	{Name: ActionScreenerScreenOut, Context: ContextScreenerList, Description: "screen out", Defaults: []string{"n"}},
	{Name: ActionScreenerClear, Context: ContextScreenerList, Description: "clear all", Defaults: []string{"X"}},
	{Name: ActionScreenerClose, Context: ContextScreenerList, Description: "back to mail", Defaults: []string{"q"}},
	{Name: ActionScreenerConfirmClear, Context: ContextScreenerConfirm, Description: "clear all unscreened email", Defaults: []string{"y", "enter"}},
	{Name: ActionScreenerCancelClear, Context: ContextScreenerConfirm, Description: "cancel", Defaults: []string{"n", "q"}},

	{Name: ActionAccountPickerNext, Context: ContextAccountPicker, Description: "next account", Defaults: []string{"down", "j"}},
	{Name: ActionAccountPickerPrevious, Context: ContextAccountPicker, Description: "previous account", Defaults: []string{"up", "k"}},
	{Name: ActionAccountPickerSelect, Context: ContextAccountPicker, Description: "switch account", Defaults: []string{"enter"}},

	{Name: ActionCalendarLineDown, Context: ContextCalendar, Description: "line down", Defaults: []string{"down", "j"}},
	{Name: ActionCalendarLineUp, Context: ContextCalendar, Description: "line up", Defaults: []string{"up", "k"}},
	{Name: ActionCalendarPageDown, Context: ContextCalendar, Description: "page down", Defaults: []string{"space", "f", "pgdown"}},
	{Name: ActionCalendarPageUp, Context: ContextCalendar, Description: "page up", Defaults: []string{"b", "pgup"}},
	{Name: ActionCalendarHalfPageDown, Context: ContextCalendar, Description: "half page down", Defaults: []string{"d", "ctrl+d"}},
	{Name: ActionCalendarHalfPageUp, Context: ContextCalendar, Description: "half page up", Defaults: []string{"u", "ctrl+u"}},
	{Name: ActionCalendarGotoTop, Context: ContextCalendar, Description: "go to top", Defaults: []string{"g"}},
	{Name: ActionCalendarGotoBottom, Context: ContextCalendar, Description: "go to bottom", Defaults: []string{"G"}},
	{Name: ActionCalendarLeft, Context: ContextCalendar, Description: "left", Defaults: []string{"left", "h"}},
	{Name: ActionCalendarRight, Context: ContextCalendar, Description: "right", Defaults: []string{"right", "l"}},
	{Name: ActionCalendarNextView, Context: ContextCalendar, Description: "next calendar view", Defaults: []string{"v"}},
	{Name: ActionCalendarTimeCategories, Context: ContextCalendar, Description: "time categories", Defaults: []string{"c"}},
	{Name: ActionCalendarHabitAdd, Context: ContextCalendar, Description: "create habit", Defaults: []string{"a"}},
	{Name: ActionCalendarHabitPrevious, Context: ContextCalendar, Description: "previous habit", Defaults: []string{"["}},
	{Name: ActionCalendarHabitNext, Context: ContextCalendar, Description: "next habit", Defaults: []string{"]"}},
	{Name: ActionCalendarHabitEdit, Context: ContextCalendar, Description: "edit habit", Defaults: []string{"e"}},
	{Name: ActionCalendarHabitDelete, Context: ContextCalendar, Description: "delete habit", Defaults: []string{"x"}},

	{Name: ActionJournalLineDown, Context: ContextJournal, Description: "line down", Defaults: []string{"down", "j"}},
	{Name: ActionJournalLineUp, Context: ContextJournal, Description: "line up", Defaults: []string{"up", "k"}},
	{Name: ActionJournalPageDown, Context: ContextJournal, Description: "page down", Defaults: []string{"space", "f", "pgdown"}},
	{Name: ActionJournalPageUp, Context: ContextJournal, Description: "page up", Defaults: []string{"b", "pgup"}},
	{Name: ActionJournalHalfPageDown, Context: ContextJournal, Description: "half page down", Defaults: []string{"d", "ctrl+d"}},
	{Name: ActionJournalHalfPageUp, Context: ContextJournal, Description: "half page up", Defaults: []string{"u", "ctrl+u"}},
	{Name: ActionJournalGotoTop, Context: ContextJournal, Description: "go to top", Defaults: []string{"g"}},
	{Name: ActionJournalGotoBottom, Context: ContextJournal, Description: "go to bottom", Defaults: []string{"G"}},
	{Name: ActionJournalLeft, Context: ContextJournal, Description: "left", Defaults: []string{"left", "h"}},
	{Name: ActionJournalRight, Context: ContextJournal, Description: "right", Defaults: []string{"right", "l"}},

	{Name: ActionMailMovePickerNext, Context: ContextMailMovePicker, Description: "next destination", Defaults: []string{"down", "j"}},
	{Name: ActionMailMovePickerPrevious, Context: ContextMailMovePicker, Description: "previous destination", Defaults: []string{"up", "k"}},
	{Name: ActionMailMovePickerChoose, Context: ContextMailMovePicker, Description: "move", Defaults: []string{"enter"}},
	{Name: ActionMailLabelPickerNext, Context: ContextMailLabelPicker, Description: "next label", Defaults: []string{"down", "j"}},
	{Name: ActionMailLabelPickerPrevious, Context: ContextMailLabelPicker, Description: "previous label", Defaults: []string{"up", "k"}},
	{Name: ActionMailLabelPickerOpen, Context: ContextMailLabelPicker, Description: "open", Defaults: []string{"enter"}},
	{Name: ActionMailCollectionPickerNext, Context: ContextMailCollectionPicker, Description: "next collection", Defaults: []string{"down", "j"}},
	{Name: ActionMailCollectionPickerPrevious, Context: ContextMailCollectionPicker, Description: "previous collection", Defaults: []string{"up", "k"}},
	{Name: ActionMailCollectionPickerOpen, Context: ContextMailCollectionPicker, Description: "open", Defaults: []string{"enter"}},
	{Name: ActionMailCollectionMembershipNext, Context: ContextMailCollectionMembership, Description: "next collection", Defaults: []string{"down", "j"}},
	{Name: ActionMailCollectionMembershipPrevious, Context: ContextMailCollectionMembership, Description: "previous collection", Defaults: []string{"up", "k"}},
	{Name: ActionMailCollectionMembershipToggle, Context: ContextMailCollectionMembership, Description: "toggle", Defaults: []string{"enter"}},
	{Name: ActionMailLabelMembershipNext, Context: ContextMailLabelMembership, Description: "next label", Defaults: []string{"down", "j"}},
	{Name: ActionMailLabelMembershipPrevious, Context: ContextMailLabelMembership, Description: "previous label", Defaults: []string{"up", "k"}},
	{Name: ActionMailLabelMembershipStage, Context: ContextMailLabelMembership, Description: "stage", Defaults: []string{"space"}},
	{Name: ActionMailLabelMembershipSave, Context: ContextMailLabelMembership, Description: "save", Defaults: []string{"enter"}},
	{Name: ActionMailLabelMembershipFocusChoices, Context: ContextMailLabelFilter, Description: "label choices", Defaults: []string{"tab", "down"}},
	{Name: ActionMailLabelMembershipFocusFilter, Context: ContextMailLabelMembership, Description: "filter labels", Defaults: []string{"/", "shift+tab"}},
	{Name: ActionMailLabelCreateSave, Context: ContextMailLabelCreate, Description: "create and apply", Defaults: []string{"enter"}},
	{Name: ActionMailCoverPickerNext, Context: ContextMailCoverPicker, Description: "next cover", Defaults: []string{"down", "j"}},
	{Name: ActionMailCoverPickerPrevious, Context: ContextMailCoverPicker, Description: "previous cover", Defaults: []string{"up", "k"}},
	{Name: ActionMailCoverPickerChoose, Context: ContextMailCoverPicker, Description: "cover", Defaults: []string{"enter"}},
	{Name: ActionMailComposeNextField, Context: ContextMailCompose, Description: "next field", Defaults: []string{"tab", "enter"}},
	{Name: ActionMailComposePreviousField, Context: ContextMailCompose, Description: "previous field", Defaults: []string{"shift+tab"}},
	{Name: ActionMailComposeSnippets, Context: ContextMailCompose, Description: "snippets", Defaults: []string{"ctrl+t"}},
	{Name: ActionMailComposeSend, Context: ContextMailCompose, Description: "send", Defaults: []string{"ctrl+s"}},
	{Name: ActionMailBulkReplyPreviewLineDown, Context: ContextMailBulkReplyPreview, Description: "line down", Defaults: []string{"down", "j"}},
	{Name: ActionMailBulkReplyPreviewLineUp, Context: ContextMailBulkReplyPreview, Description: "line up", Defaults: []string{"up", "k"}},
	{Name: ActionMailBulkReplyPreviewPageDown, Context: ContextMailBulkReplyPreview, Description: "page down", Defaults: []string{"space", "f", "pgdown"}},
	{Name: ActionMailBulkReplyPreviewPageUp, Context: ContextMailBulkReplyPreview, Description: "page up", Defaults: []string{"b", "pgup"}},
	{Name: ActionMailBulkReplyPreviewHalfPageDown, Context: ContextMailBulkReplyPreview, Description: "half page down", Defaults: []string{"d", "ctrl+d"}},
	{Name: ActionMailBulkReplyPreviewHalfPageUp, Context: ContextMailBulkReplyPreview, Description: "half page up", Defaults: []string{"u", "ctrl+u"}},
	{Name: ActionMailBulkReplyPreviewGotoTop, Context: ContextMailBulkReplyPreview, Description: "go to top", Defaults: []string{"g"}},
	{Name: ActionMailBulkReplyPreviewGotoBottom, Context: ContextMailBulkReplyPreview, Description: "go to bottom", Defaults: []string{"G"}},
	{Name: ActionMailBulkReplyPreviewLeft, Context: ContextMailBulkReplyPreview, Description: "left", Defaults: []string{"left", "h"}},
	{Name: ActionMailBulkReplyPreviewRight, Context: ContextMailBulkReplyPreview, Description: "right", Defaults: []string{"right", "l"}},
	{Name: ActionMailBulkReplyPreviewWrite, Context: ContextMailBulkReplyPreview, Description: "write reply", Defaults: []string{"enter"}},
	{Name: ActionMailBulkReplySend, Context: ContextMailBulkReplyCompose, Description: "send to all", Defaults: []string{"ctrl+s"}},
	{Name: ActionMailSearchSubmit, Context: ContextMailSearchForm, Description: "search", Defaults: []string{"enter"}},
	{Name: ActionMailReaderSearchSubmit, Context: ContextMailReaderSearchForm, Description: "search", Defaults: []string{"enter"}},
	{Name: ActionMailLimitNextField, Context: ContextMailLimitForm, Description: "next field", Defaults: []string{"tab"}},
	{Name: ActionMailLimitPreviousField, Context: ContextMailLimitForm, Description: "previous field", Defaults: []string{"shift+tab"}},
	{Name: ActionMailLimitApply, Context: ContextMailLimitForm, Description: "apply", Defaults: []string{"enter"}},
	{Name: ActionMailJumpSubmit, Context: ContextMailJumpForm, Description: "jump", Defaults: []string{"enter"}},

	{Name: ActionContactsFormNextField, Context: ContextContactsForm, Description: "next field", Defaults: []string{"tab", "enter"}},
	{Name: ActionContactsFormPreviousField, Context: ContextContactsForm, Description: "previous field", Defaults: []string{"shift+tab"}},
	{Name: ActionContactsFormSave, Context: ContextContactsForm, Description: "save", Defaults: []string{"ctrl+s"}},
	{Name: ActionContactsNoteFormSave, Context: ContextContactsNoteForm, Description: "save note", Defaults: []string{"ctrl+s"}},
	{Name: ActionCalendarHabitFormNextField, Context: ContextCalendarHabitForm, Description: "next field", Defaults: []string{"tab", "enter"}},
	{Name: ActionCalendarHabitFormPreviousField, Context: ContextCalendarHabitForm, Description: "previous field", Defaults: []string{"shift+tab"}},
	{Name: ActionCalendarHabitFormSave, Context: ContextCalendarHabitForm, Description: "save", Defaults: []string{"ctrl+s"}},
	{Name: ActionTimeCategoriesNext, Context: ContextTimeCategories, Description: "next category", Defaults: []string{"down", "j"}},
	{Name: ActionTimeCategoriesPrevious, Context: ContextTimeCategories, Description: "previous category", Defaults: []string{"up", "k"}},
	{Name: ActionTimeCategoriesCreate, Context: ContextTimeCategories, Description: "new", Defaults: []string{"n"}},
	{Name: ActionTimeCategoriesRename, Context: ContextTimeCategories, Description: "rename", Defaults: []string{"enter", "r"}},
	{Name: ActionTimeCategoriesDelete, Context: ContextTimeCategories, Description: "delete", Defaults: []string{"x"}},
	{Name: ActionTimeCategoriesClose, Context: ContextTimeCategories, Description: "back", Defaults: []string{"q"}},
	{Name: ActionTimeCategoryFormSave, Context: ContextTimeCategoryForm, Description: "save", Defaults: []string{"enter"}},
}

type Map struct {
	bindings  map[string][]string
	byContext map[Context]map[string]string
}

func Defaults() Map {
	resolved, err := Resolve(nil)
	if err != nil {
		panic(err)
	}
	return resolved
}

func Description(name string) string {
	for _, action := range actions {
		if action.Name == name {
			return action.Description
		}
	}
	return ""
}

func Catalog() []Action {
	catalog := make([]Action, len(actions))
	for i, action := range actions {
		catalog[i] = action
		catalog[i].Defaults = slices.Clone(action.Defaults)
	}
	return catalog
}

func Resolve(overrides map[string][]string) (Map, error) {
	catalog := make(map[string]Action, len(actions))
	bindings := make(map[string][]string, len(actions))
	for _, action := range actions {
		catalog[action.Name] = action
		bindings[action.Name] = slices.Clone(action.Defaults)
	}

	names := make([]string, 0, len(overrides))
	for name := range overrides {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		action, ok := catalog[name]
		if !ok {
			return Map{}, fmt.Errorf("unknown TUI action %q; run 'hey config keys defaults' to list supported actions", name)
		}
		keys := slices.Clone(overrides[name])
		if action.Required && len(keys) == 0 {
			return Map{}, fmt.Errorf("TUI action %q must have at least one key", name)
		}
		bindings[name] = keys
	}

	byContext := make(map[Context]map[string]string)
	for _, action := range actions {
		seen := make(map[string]struct{}, len(bindings[action.Name]))
		for i, raw := range bindings[action.Name] {
			key := CanonicalKey(raw)
			bindings[action.Name][i] = key
			if err := ValidateKey(key); err != nil {
				return Map{}, fmt.Errorf("TUI action %q: %w", action.Name, err)
			}
			if _, duplicate := seen[key]; duplicate {
				return Map{}, fmt.Errorf("TUI action %q repeats key %q", action.Name, key)
			}
			seen[key] = struct{}{}
			if byContext[action.Context] == nil {
				byContext[action.Context] = make(map[string]string)
			}
			if existing := byContext[action.Context][key]; existing != "" {
				return Map{}, fmt.Errorf("TUI key %q conflicts between %q and %q", key, existing, action.Name)
			}
			byContext[action.Context][key] = action.Name
		}
	}
	for _, contexts := range activeContextSets {
		used := make(map[string]string)
		for _, context := range contexts {
			for key, action := range byContext[context] {
				if existing := used[key]; existing != "" && existing != action {
					return Map{}, fmt.Errorf("TUI key %q conflicts between %q and %q", key, existing, action)
				}
				used[key] = action
			}
		}
	}
	return Map{bindings: bindings, byContext: byContext}, nil
}

var activeContextSets = [][]Context{
	{ContextGlobal, ContextSectionNav, ContextMailNav},
	{ContextGlobal, ContextSubnav, ContextMailNav},
	{ContextGlobal, ContextMailNav, ContextMailList},
	{ContextGlobal, ContextMailNav, ContextMailReader},
	{ContextGlobal, ContextContactsList},
	{ContextGlobal, ContextContactsDetail},
	{ContextGlobal, ContextAccountPicker},
	{ContextGlobal, ContextCalendar},
	{ContextGlobal, ContextJournal},
}

func ValidateKey(key string) error {
	if key == "" {
		return fmt.Errorf("key must not be empty")
	}
	if key == "esc" || key == "escape" || key == "ctrl+c" {
		return fmt.Errorf("key %q is reserved", key)
	}
	if utf8.RuneCountInString(key) == 1 {
		r, _ := utf8.DecodeRuneInString(key)
		if unicode.IsGraphic(r) && !unicode.IsSpace(r) && !isBidiControl(r) {
			return nil
		}
	}
	named := map[string]bool{
		"up": true, "down": true, "left": true, "right": true,
		"enter": true, "tab": true, "shift+tab": true, "space": true,
		"pgup": true, "pgdown": true, "home": true, "end": true,
		"backspace": true, "delete": true, "insert": true,
	}
	if named[key] {
		return nil
	}
	if strings.HasPrefix(key, "ctrl+") {
		rest := strings.TrimPrefix(key, "ctrl+")
		if len(rest) == 1 && rest[0] >= 'a' && rest[0] <= 'z' {
			return nil
		}
	}
	return fmt.Errorf("unsupported key %q", key)
}

func isBidiControl(r rune) bool {
	switch {
	case r == 0x061c, r == 0x200e, r == 0x200f:
		return true
	case r >= 0x202a && r <= 0x202e:
		return true
	case r >= 0x2066 && r <= 0x2069:
		return true
	default:
		return false
	}
}

func CanonicalKey(key string) string {
	if key == " " {
		return "space"
	}
	if key == "escape" {
		return "esc"
	}
	return key
}

func (m Map) Empty() bool {
	return len(m.bindings) == 0
}

func (m Map) Action(context Context, key string) string {
	return m.byContext[context][CanonicalKey(key)]
}

func (m Map) Matches(action, key string) bool {
	return slices.Contains(m.bindings[action], CanonicalKey(key))
}

func (m Map) Keys(action string) []string {
	return slices.Clone(m.bindings[action])
}

func (m Map) Label(action string) string {
	return strings.Join(m.bindings[action], "/")
}

func (m Map) Primary(action string) string {
	if keys := m.bindings[action]; len(keys) > 0 {
		return keys[0]
	}
	return ""
}

func (m Map) Bindings() map[string][]string {
	bindings := make(map[string][]string, len(m.bindings))
	for action, keys := range m.bindings {
		bindings[action] = slices.Clone(keys)
	}
	return bindings
}
