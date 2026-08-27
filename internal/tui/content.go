package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/basecamp/hey-cli/internal/mail"
)

// formatDisplayDate renders a timestamp as "Nov 24, 2025" in the reader's own zone, which
// is the only zone the day is right in: a thread that arrived at 23:30 UTC belongs to the
// next day east of it.
func formatDisplayDate(ts time.Time) string {
	if ts.IsZero() {
		return ""
	}
	return ts.Local().Format("Jan 2, 2006")
}

// formatDisplayDateTime is for a thread's entries, where the day is not enough: a
// back-and-forth answered within the hour is several entries on one date, and which
// came when is the thing the reader is reading down the thread to find out.
func formatDisplayDateTime(ts time.Time) string {
	if ts.IsZero() {
		return ""
	}
	return ts.Local().Format("Jan 2, 2006 15:04")
}

// listPaging is where a list that grows as the reader scrolls keeps its place in what the
// server holds: the cursor for the page after the deepest one read, empty once there is
// nothing left to read; what the top page held when it was last read, which is exactly how
// much of the list a live re-read replaces; how many pages deep the list has grown; and
// whether the next page is already on its way, so the bottom is only asked for once.
type listPaging struct {
	nextPage string
	headIDs  map[int64]struct{}
	pages    int
	loading  bool
}

func (p *listPaging) reset() {
	*p = listPaging{}
}

// read starts the list over at its top page.
func (p *listPaging) read(headIDs map[int64]struct{}, nextPage string) {
	p.headIDs = headIDs
	p.pages = 1
	p.nextPage = nextPage
	p.loading = false
}

// grew records a page arriving below the list. An empty page is the end of it whatever
// cursor came with it: paging on from there would ask the same question forever.
func (p *listPaging) grew(rowsRead int, nextPage string) {
	p.pages++
	p.loading = false
	if rowsRead == 0 {
		p.nextPage = ""
	} else {
		p.nextPage = nextPage
	}
}

// refreshed records the top page having been read again. The cursor for what comes next
// belongs to the deepest page, so a re-read of the top only moves it while the top page is
// the whole list — below that the reader has already walked past it.
func (p *listPaging) refreshed(headIDs map[int64]struct{}, nextPage string) {
	p.headIDs = headIDs
	if p.pages <= 1 {
		p.pages = 1
		p.nextPage = nextPage
	}
}

func (p *listPaging) hasMore() bool {
	return p.nextPage != ""
}

// loadMoreThreshold is how close to the bottom of a list the cursor comes before the next
// page is read. A page arrives while there is still something left to scroll through,
// rather than after the cursor has already stopped against the end.
const loadMoreThreshold = 5

// noSelection is the cursor of a list with nothing the reader can reach: every row is
// under the cover, so there is nothing to open, act on or select.
const noSelection = -1

// contentList renders a scrollable list of postings with a cursor.
type contentMutationAnchor struct {
	postingID      int64
	fallback       int
	screenRow      int
	preferredStart int
}

type contentList struct {
	postings      []mail.Posting // authoritative loaded rows
	visibleRaw    []int          // visible position to postings index
	limit         listLimit
	cursor        int
	scrollOff     int
	width         int
	height        int // visible rows (each posting takes 2 lines)
	hideSeenState bool
	selected      map[int64]struct{}

	cover          coverPreset // art that hides Previously Seen, coverNone for none
	coverPeeked    bool        // the reader lifted the cover to get at what is under it
	coverSearching bool        // more Imbox pages are being read to locate the covered fold
	coverArt       coverRenderer
}

// setCover puts art over Previously Seen. Setting it closes the cover, so a box
// arrives covered rather than however the last one was left, and whatever the
// cursor and the selection were on goes out from under the art with it.
func (c *contentList) setCover(preset coverPreset) {
	c.cover = preset
	c.coverPeeked = false
	c.settleCover()
}

// toggleCoverPeek lifts the cover off Previously Seen, or puts it back.
func (c *contentList) toggleCoverPeek() {
	if c.coverPeeked {
		c.coverPeeked = false
		c.settleCover()
		return
	}

	// The lid is pinned to the bottom of the viewport, not to whichever unseen
	// row happens to be last on screen. Lifting it therefore takes the reader to
	// the fold it represented instead of merely filling the art's old rows with
	// more unseen mail from above the fold.
	coveredRawIndex := c.coveredFrom()
	c.coverPeeked = true
	c.rebuildProjectionPreservingCursor()
	if position := c.visiblePositionForRaw(coveredRawIndex); position >= 0 {
		c.moveToVisible(position)
	}
}

// settleCover keeps the cursor and the selection out from under the cover. A
// re-read, or a thread the reader just opened turning seen, otherwise slides
// them under it, leaving a cursor on a row nobody can see and a bulk action
// aimed at threads the reader thinks are put away.
func (c *contentList) settleCover() {
	c.rebuildProjectionPreservingCursor()
	c.dropCoveredSelection()
}

// coveredFrom is the index of the first Previously Seen posting while the cover
// is down, or -1 when nothing is hidden. Everything from there on is under the
// art: out of reach, and not rendered.
func (c *contentList) coveredFrom() int {
	if c.cover == coverNone || c.coverPeeked || c.hideSeenState {
		return -1
	}
	if index := c.firstPreviouslySeen(); index >= 0 {
		return index
	}
	if c.coverSearching {
		return len(c.postings)
	}
	return -1
}

func (c *contentList) firstPreviouslySeen() int {
	for i := range c.postings {
		if sectionOf(c.postings[i]) == sectionPreviouslySeen {
			return i
		}
	}
	return -1
}

// visibleCount is how many postings the reader can move through and act on after both the
// local limit and the Imbox cover have projected the authoritative backing list.
func (c *contentList) visibleCount() int {
	return len(c.visibleRaw)
}

// itemCount is kept as the cover vocabulary used by its tests. Navigation should use the
// visible projection instead.
func (c *contentList) itemCount() int {
	return c.visibleCount()
}

func (c *contentList) rawIndexForVisible(position int) int {
	if position < 0 || position >= c.visibleCount() {
		return -1
	}
	return c.visibleRaw[position]
}

func (c *contentList) visiblePositionForRaw(rawIndex int) int {
	for position, projectedRawIndex := range c.visibleRaw {
		if projectedRawIndex == rawIndex {
			return position
		}
	}
	return -1
}

func (c *contentList) visiblePosting(position int) *mail.Posting {
	rawIndex := c.rawIndexForVisible(position)
	if rawIndex < 0 {
		return nil
	}
	return &c.postings[rawIndex]
}

func (c *contentList) moveToVisible(position int) {
	if c.visibleCount() == 0 {
		c.cursor = noSelection
		c.scrollOff = 0
		return
	}
	c.cursor = min(max(position, 0), c.visibleCount()-1)
	c.ensureVisible()
}

func (c *contentList) dropCoveredSelection() {
	from := c.coveredFrom()
	if from < 0 {
		return
	}
	for id := range c.selected {
		for rawIndex := from; rawIndex < len(c.postings); rawIndex++ {
			if c.postings[rawIndex].ID == id {
				delete(c.selected, id)
				break
			}
		}
	}
}

func (c *contentList) projectedRawIndexes() []int {
	coveredFrom := c.coveredFrom()
	projected := make([]int, 0, len(c.postings))
	for rawIndex := range c.postings {
		if coveredFrom >= 0 && rawIndex >= coveredFrom {
			break
		}
		if c.limit.matches(c.postings[rawIndex]) {
			projected = append(projected, rawIndex)
		}
	}
	return projected
}

func (c *contentList) rebuildProjectionPreservingCursor() {
	fallback := c.cursor
	cursorID := int64(0)
	hasCursor := false
	if posting := c.selectedPosting(); posting != nil {
		cursorID = posting.ID
		hasCursor = true
	}
	c.rebuildProjection(cursorID, hasCursor, fallback)
}

func (c *contentList) rebuildProjection(cursorID int64, hasCursor bool, fallback int) {
	c.visibleRaw = c.projectedRawIndexes()
	if len(c.visibleRaw) == 0 {
		c.cursor = noSelection
		c.scrollOff = 0
		return
	}
	c.cursor = min(max(fallback, 0), len(c.visibleRaw)-1)
	if hasCursor {
		cursorRawIndex := -1
		for rawIndex := range c.postings {
			if c.postings[rawIndex].ID == cursorID {
				cursorRawIndex = rawIndex
				break
			}
		}
		if position := c.visiblePositionForRaw(cursorRawIndex); position >= 0 {
			c.cursor = position
		} else if cursorRawIndex >= 0 {
			bestDistance := len(c.postings) + 1
			for position, rawIndex := range c.visibleRaw {
				distance := rawIndex - cursorRawIndex
				if distance < 0 {
					distance = -distance
				}
				if distance <= bestDistance {
					c.cursor = position
					bestDistance = distance
				}
			}
		}
	}
	c.scrollOff = min(max(c.scrollOff, 0), len(c.visibleRaw)-1)
	c.ensureVisible()
}

func (c *contentList) setLimit(limit listLimit) {
	fallback := c.cursor
	cursorID := int64(0)
	hasCursor := false
	if posting := c.selectedPosting(); posting != nil {
		cursorID = posting.ID
		hasCursor = true
	}
	c.limit = limit.normalized()
	c.rebuildProjection(cursorID, hasCursor, fallback)
}

func (c *contentList) restoreCursor(postingID int64, fallback int) {
	c.rebuildProjection(postingID, postingID != 0, fallback)
}

// mutationAnchor chooses a row unaffected by a local mutation. If the cursor row itself
// changes section or leaves the list, the following unaffected row takes its place, then
// the preceding one. This keeps filing and seen actions from carrying the viewport to the
// changed row's new server ordering.
func (c *contentList) mutationAnchor(changed map[int64]struct{}) contentMutationAnchor {
	anchor := contentMutationAnchor{fallback: c.cursor, preferredStart: c.scrollOff}
	if c.cursor == noSelection || c.visibleCount() == 0 {
		return anchor
	}
	anchor.screenRow = c.postingRowFrom(c.scrollOff, c.cursor)
	if posting := c.selectedPosting(); posting != nil {
		if _, changes := changed[posting.ID]; !changes {
			anchor.postingID = posting.ID
			return anchor
		}
	}
	for position := c.cursor + 1; position < c.visibleCount(); position++ {
		if posting := c.visiblePosting(position); posting != nil {
			if _, changes := changed[posting.ID]; !changes {
				anchor.postingID = posting.ID
				return anchor
			}
		}
	}
	for position := c.cursor - 1; position >= 0; position-- {
		if posting := c.visiblePosting(position); posting != nil {
			if _, changes := changed[posting.ID]; !changes {
				anchor.postingID = posting.ID
				return anchor
			}
		}
	}
	return anchor
}

func (c *contentList) restoreMutationAnchor(anchor contentMutationAnchor) {
	c.rebuildProjection(anchor.postingID, anchor.postingID != 0, anchor.fallback)
	if c.cursor == noSelection {
		return
	}
	bestStart := c.scrollOff
	bestDistance := c.listHeight() + 1
	bestPreference := c.visibleCount() + 1
	for start := 0; start <= c.cursor; start++ {
		if c.cursor >= start+c.visibleItemsFrom(start) {
			continue
		}
		row := c.postingRowFrom(start, c.cursor)
		distance := absInt(row - anchor.screenRow)
		preference := absInt(start - anchor.preferredStart)
		if distance < bestDistance || (distance == bestDistance && preference < bestPreference) {
			bestStart, bestDistance, bestPreference = start, distance, preference
		}
	}
	c.scrollOff = bestStart
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// clampCursor keeps the cursor on a row the reader can reach. With everything under the
// cover there is no such row, and the cursor says so rather than resting on the first
// hidden posting.
func (c *contentList) clampCursor() {
	if c.visibleCount() == 0 {
		c.cursor = noSelection
		c.scrollOff = 0
		return
	}
	last := c.visibleCount() - 1
	c.cursor = min(max(c.cursor, 0), last)
	c.scrollOff = min(c.scrollOff, last)
	c.ensureVisible()
}

func (c *contentList) setPostings(postings []mail.Posting) {
	if !c.hideSeenState {
		postings = partitionSections(postings)
	}
	c.postings = postings
	c.cursor = 0
	c.scrollOff = 0
	c.clearSelected()
	c.visibleRaw = c.projectedRawIndexes()
	c.clampCursor()
}

// growPostings adds the page after the one at the bottom of the list. A posting the list
// already shows is dropped rather than added again: a thread that sank in the ordering
// between two reads would otherwise arrive on two pages.
func (c *contentList) growPostings(more []mail.Posting) {
	grown := c.postings
	shown := postingIDs(c.postings)
	for _, posting := range more {
		if _, alreadyShown := shown[posting.ID]; !alreadyShown {
			grown = append(grown, posting)
		}
	}
	c.keepPlaceIn(grown)
}

// refreshHead replaces the top page of the list with a newly read one and leaves the pages
// the reader scrolled down to as they were read. headIDs is what the top page held the
// last time it was read, so a thread that has since left it goes with it rather than
// sinking into the list below.
func (c *contentList) refreshHead(head []mail.Posting, headIDs map[int64]struct{}) {
	fresh := postingIDs(head)
	refreshed := append([]mail.Posting(nil), head...)
	for _, posting := range c.postings {
		_, wasInHead := headIDs[posting.ID]
		_, isInHead := fresh[posting.ID]
		if !wasInHead && !isInHead {
			refreshed = append(refreshed, posting)
		}
	}
	c.keepPlaceIn(refreshed)
}

func postingIDs(postings []mail.Posting) map[int64]struct{} {
	ids := make(map[int64]struct{}, len(postings))
	for _, posting := range postings {
		ids[posting.ID] = struct{}{}
	}
	return ids
}

// keepPlaceIn puts the list on a newly assembled set of postings while the user is looking
// at it, so the reader keeps their place: the cursor stays on the posting it was on, the
// window stays where it was scrolled to, and a multi-selection keeps every row that is
// still there. A posting that left the box takes the cursor or its selection with it.
func (c *contentList) keepPlaceIn(postings []mail.Posting) {
	if !c.hideSeenState {
		postings = partitionSections(postings)
	}
	var cursorID int64
	if posting := c.selectedPosting(); posting != nil {
		cursorID = posting.ID
	}

	fallback := c.cursor
	c.postings = postings
	c.rebuildProjection(cursorID, cursorID != 0, fallback)
	c.keepSelected()
	c.dropCoveredSelection()
}

// keepSelected drops the postings that are no longer in the list from the selection.
func (c *contentList) keepSelected() {
	if len(c.selected) == 0 {
		return
	}
	remaining := make(map[int64]struct{}, len(c.selected))
	for _, posting := range c.postings {
		if _, wasSelected := c.selected[posting.ID]; wasSelected {
			remaining[posting.ID] = struct{}{}
		}
	}
	c.selected = remaining
}

// postingSection is the group a posting belongs to in the Imbox. On the server
// a posting's read state is one of unseen, bubbled up or seen, and the web app
// stacks the sections in that order.
type postingSection int

const (
	sectionBubbledUp postingSection = iota
	sectionNewForYou
	sectionPreviouslySeen
)

var postingSections = []postingSection{sectionBubbledUp, sectionNewForYou, sectionPreviouslySeen}

func sectionOf(p mail.Posting) postingSection {
	switch {
	case p.BubbledUp:
		return sectionBubbledUp
	case !p.Seen:
		return sectionNewForYou
	default:
		return sectionPreviouslySeen
	}
}

func (s postingSection) label() string {
	switch s {
	case sectionBubbledUp:
		return "Bubbled Up"
	case sectionNewForYou:
		return "New for You"
	default:
		return "Previously Seen"
	}
}

// partitionSections groups postings by section, keeping the relative order
// inside each group.
func partitionSections(postings []mail.Posting) []mail.Posting {
	ordered := make([]mail.Posting, 0, len(postings))
	for _, section := range postingSections {
		for _, p := range postings {
			if sectionOf(p) == section {
				ordered = append(ordered, p)
			}
		}
	}
	return ordered
}

// markSeen moves a posting into "Previously Seen", clearing the bubbled up
// state the way Postings::SeenController does.
func (c *contentList) markSeen(index int) {
	if index < 0 || index >= len(c.postings) {
		return
	}
	changed := map[int64]struct{}{c.postings[index].ID: {}}
	anchor := c.mutationAnchor(changed)
	c.postings[index].Seen = true
	c.postings[index].BubbledUp = false
	if !c.hideSeenState {
		c.postings = partitionSections(c.postings)
	}
	c.restoreMutationAnchor(anchor)
	c.dropCoveredSelection()
}

// markUnseen moves a posting to the front of "New for You", including one the reader is
// deliberately taking out of "Bubbled Up". HEY gives the restored posting a fresh
// observation time, so it follows the bubbled-up rows and precedes every other unseen row.
func (c *contentList) markUnseen(index int) {
	c.postings[index].Seen = false
	c.postings[index].BubbledUp = false
	if c.hideSeenState {
		c.rebuildProjectionPreservingCursor()
		return
	}

	cursorID := int64(0)
	if posting := c.selectedPosting(); posting != nil {
		cursorID = posting.ID
	}
	fallback := c.cursor
	posting := c.postings[index]
	c.postings = append(c.postings[:index], c.postings[index+1:]...)
	insertAt := 0
	for insertAt < len(c.postings) && sectionOf(c.postings[insertAt]) == sectionBubbledUp {
		insertAt++
	}
	c.postings = append(c.postings, mail.Posting{})
	copy(c.postings[insertAt+1:], c.postings[insertAt:])
	c.postings[insertAt] = posting
	c.rebuildProjection(cursorID, cursorID != 0, fallback)
	c.dropCoveredSelection()
}

func (c *contentList) removeIDs(ids []int64) {
	removed := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		removed[id] = struct{}{}
	}
	anchor := c.mutationAnchor(removed)
	kept := make([]mail.Posting, 0, len(c.postings))
	for _, posting := range c.postings {
		if _, remove := removed[posting.ID]; !remove {
			kept = append(kept, posting)
		}
	}
	c.postings = kept
	c.restoreMutationAnchor(anchor)
	c.keepSelected()
	c.dropCoveredSelection()
}

func (c *contentList) removeAt(rawIndex int) {
	if rawIndex < 0 || rawIndex >= len(c.postings) {
		return
	}
	c.removeIDs([]int64{c.postings[rawIndex].ID})
}

func (c *contentList) setMutedIDs(ids []int64, muted bool) {
	changed := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		changed[id] = struct{}{}
	}
	for rawIndex := range c.postings {
		if _, ok := changed[c.postings[rawIndex].ID]; ok {
			c.postings[rawIndex].Muted = muted
		}
	}
}

func (c *contentList) markUnseenIDs(ids []int64) {
	changed := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		changed[id] = struct{}{}
	}
	anchor := c.mutationAnchor(changed)
	for rawIndex := range c.postings {
		if _, ok := changed[c.postings[rawIndex].ID]; !ok {
			continue
		}
		c.postings[rawIndex].Seen = false
		c.postings[rawIndex].BubbledUp = false
	}
	if !c.hideSeenState {
		c.postings = partitionSections(c.postings)
	}
	c.restoreMutationAnchor(anchor)
	c.dropCoveredSelection()
}

func (c *contentList) markSeenIDs(ids []int64) {
	marked := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		marked[id] = struct{}{}
	}
	anchor := c.mutationAnchor(marked)
	for rawIndex := range c.postings {
		if _, ok := marked[c.postings[rawIndex].ID]; !ok {
			continue
		}
		c.postings[rawIndex].Seen = true
		c.postings[rawIndex].BubbledUp = false
	}
	if !c.hideSeenState {
		c.postings = partitionSections(c.postings)
	}
	c.restoreMutationAnchor(anchor)
	c.dropCoveredSelection()
}

func (c *contentList) setSize(w, h int) {
	changed := c.width != w || c.height != h
	c.width = w
	c.height = h
	if changed {
		c.clampCursor()
	}
}

func (c *contentList) moveUp() {
	if c.cursor > 0 {
		c.moveToVisible(c.cursor - 1)
	}
}

func (c *contentList) moveDown() {
	if c.cursor < c.visibleCount()-1 {
		c.moveToVisible(c.cursor + 1)
	}
}

func (c *contentList) moveToTop() {
	c.moveToVisible(0)
}

func (c *contentList) moveToBottom() {
	c.moveToVisible(c.visibleCount() - 1)
}

func (c *contentList) pageDown() {
	c.moveWindowByRows(c.listHeight())
}

func (c *contentList) pageUp() {
	c.moveWindowByRows(-c.listHeight())
}

func (c *contentList) halfPageDown() {
	c.moveWindowByRows(max(c.listHeight()/2, 1))
}

func (c *contentList) halfPageUp() {
	c.moveWindowByRows(-max(c.listHeight()/2, 1))
}

// moveWindowByRows shifts the rendered window rather than guessing how many postings a
// page contains. Section headings cost one row and each posting costs two, so preserving
// the cursor's screen row has to be calculated from the same accounting as view.
func (c *contentList) moveWindowByRows(delta int) {
	if c.cursor == noSelection || delta == 0 {
		return
	}
	relativeRow := c.postingRowFrom(c.scrollOff, c.cursor)
	start := c.scrollOff
	if delta > 0 {
		start = c.positionAfterRows(start, delta)
		if start == c.visibleCount()-1 {
			start = c.bottomWindowStart()
		}
		if start == c.scrollOff {
			c.moveToBottom()
			return
		}
	} else {
		start = c.positionBeforeRows(start, -delta)
		if start == c.scrollOff {
			c.moveToTop()
			return
		}
	}

	c.scrollOff = start
	c.cursor = c.positionNearestRow(start, relativeRow)
}

func (c *contentList) positionAfterRows(start, rows int) int {
	used := 0
	position := start
	for position < c.visibleCount() {
		cost := c.rowCostAt(position)
		if used+cost > rows {
			break
		}
		used += cost
		position++
	}
	if position == start && position < c.visibleCount()-1 {
		position++
	}
	return min(position, c.visibleCount()-1)
}

func (c *contentList) bottomWindowStart() int {
	start := c.visibleCount() - 1
	used := c.rowCostAt(start)
	for start > 0 {
		cost := c.rowCostAt(start - 1)
		if used+cost > c.listHeight() {
			break
		}
		used += cost
		start--
	}
	return max(start, 0)
}

func (c *contentList) positionBeforeRows(start, rows int) int {
	used := 0
	position := start
	for position > 0 {
		cost := c.rowCostAt(position - 1)
		if used+cost > rows {
			break
		}
		used += cost
		position--
	}
	if position == start && position > 0 {
		position--
	}
	return position
}

func (c *contentList) positionNearestRow(start, row int) int {
	end := min(start+c.visibleItemsFrom(start), c.visibleCount())
	best := start
	bestDistance := c.listHeight() + 1
	for position := start; position < end; position++ {
		distance := c.postingRowFrom(start, position) - row
		if distance < 0 {
			distance = -distance
		}
		if distance < bestDistance {
			best = position
			bestDistance = distance
		}
	}
	return best
}

func (c *contentList) postingRowFrom(start, position int) int {
	row := 0
	for i := start; i < position; i++ {
		row += c.rowCostAt(i)
	}
	if c.sectionLabelAt(position) != "" {
		row++
	}
	return row
}

func (c *contentList) rowCostAt(position int) int {
	rows := 2
	if c.sectionLabelAt(position) != "" {
		rows++
	}
	return rows
}

// listHeight is the rows the postings get. A cover holds back its divider and a
// stable block of art at the bottom, so scrolling a section header on or off screen
// cannot resize and repaint the pattern.
func (c *contentList) listHeight() int {
	rows := c.coverRows()
	if c.coveredFrom() < 0 {
		return c.height
	}
	return max(c.height-1-rows, 0)
}

// coverRows is based on the whole reachable part of the covered Imbox, rather than the
// particular slice on screen. A short list gives the cover all remaining rows; a long
// one keeps a fixed floor. Either way its geometry is invariant while the reader scrolls.
func (c *contentList) coverRows() int {
	if c.coveredFrom() < 0 || c.height-1 < coverMinRows {
		return 0
	}
	postingLimit := c.height - 1 - coverMinRows
	if c.visibleCount() > 0 && postingLimit < c.rowCostAt(0) {
		return 0
	}
	needed := 0
	for position := range c.visibleCount() {
		needed += c.rowCostAt(position)
	}
	if needed > postingLimit {
		return coverMinRows
	}
	return c.height - 1 - needed
}

// visibleItemsFrom reports how many postings fit from start, including only
// the section headers that the resulting window renders.
// renderedPostings returns copies of exactly the rows view draws in its list window.
// Loaded rows below it, limited rows and covered Previously Seen rows are absent.
func (c *contentList) renderedPostings() []mail.Posting {
	if c.visibleCount() == 0 || c.scrollOff < 0 || c.scrollOff >= c.visibleCount() {
		return nil
	}
	count := min(c.visibleItemsFrom(c.scrollOff), c.visibleCount()-c.scrollOff)
	postings := make([]mail.Posting, 0, count)
	for position := c.scrollOff; position < c.scrollOff+count; position++ {
		if posting := c.visiblePosting(position); posting != nil {
			postings = append(postings, *posting)
		}
	}
	return postings
}

func (c *contentList) visibleItemsFrom(start int) int {
	rows := 0
	count := 0
	height := c.listHeight()
	for i := start; i < c.visibleCount(); i++ {
		postingRows := c.rowCostAt(i)
		if rows+postingRows > height {
			break
		}
		rows += postingRows
		count++
	}
	return max(count, 1)
}

func (c *contentList) sectionLabelAt(position int) string {
	if c.hideSeenState {
		return ""
	}
	posting := c.visiblePosting(position)
	if posting == nil {
		return ""
	}
	section := sectionOf(*posting)
	previous := c.visiblePosting(position - 1)
	if previous == nil || sectionOf(*previous) != section {
		return section.label()
	}
	return ""
}

// hasRowsBelow reports whether the list carries on past the bottom of the window. A list
// that does not is a list the reader can see the end of, which is a reason to read the page
// below it without waiting to be asked.
//
// Rows under the cover count. They are not rows the reader can scroll into, but a covered
// Imbox that has run out of unseen threads has nothing worth reading on for: the box is
// ordered by seen first (haystack's `render_box` sorts `[ :seen, observed_at: :desc ]`), so
// every posting after the first seen one is seen too. Counting only what the reader can
// reach makes such a list read the box to its end a page at a time, each page landing
// entirely under the art and asking for the next.
func (c *contentList) hasRowsBelow() bool {
	return c.scrollOff+c.visibleItemsFrom(c.scrollOff) < len(c.postings)
}

func (c *contentList) ensureVisible() {
	if c.cursor < c.scrollOff {
		c.scrollOff = c.cursor
		return
	}
	if c.cursor < c.scrollOff+c.visibleItemsFrom(c.scrollOff) {
		return
	}

	// Fill the window backwards from the cursor without moving above the
	// previous offset. Capacity can grow after a section header scrolls away.
	start := c.cursor
	for start > c.scrollOff {
		candidate := start - 1
		if c.cursor >= candidate+c.visibleItemsFrom(candidate) {
			break
		}
		start = candidate
	}
	c.scrollOff = start
}

// selectedPosting is the posting under the cursor, or nil when the cursor is on nothing the
// reader can reach. What is under the cover is not on screen, so it is not what a key press
// means either.
func (c *contentList) selectedPosting() *mail.Posting {
	return c.visiblePosting(c.cursor)
}

func (c *contentList) toggleSelected() bool {
	posting := c.selectedPosting()
	if posting == nil {
		return false
	}
	if c.selected == nil {
		c.selected = make(map[int64]struct{})
	}
	if _, exists := c.selected[posting.ID]; exists {
		delete(c.selected, posting.ID)
		return false
	}
	c.selected[posting.ID] = struct{}{}
	return true
}

// toggleAllVisible deliberately replaces rather than extends the selection. The first L
// makes the operation exactly the limited projection, excluding hidden rows and any old
// hidden selection; a second L on that exact set clears it.
func (c *contentList) allVisibleSelected() bool {
	if c.visibleCount() == 0 || len(c.selected) != c.visibleCount() {
		return false
	}
	for position := range c.visibleCount() {
		if _, ok := c.selected[c.visiblePosting(position).ID]; !ok {
			return false
		}
	}
	return true
}

func (c *contentList) toggleAllVisible() bool {
	if c.allVisibleSelected() {
		c.clearSelected()
		return false
	}
	selected := make(map[int64]struct{}, c.visibleCount())
	for position := range c.visibleCount() {
		selected[c.visiblePosting(position).ID] = struct{}{}
	}
	c.selected = selected
	return len(selected) > 0
}

func (c *contentList) selectedCount() int {
	return len(c.selectedIDs())
}

// selectedIDs is what a bulk action aims at. A local limit only hides a selected posting,
// so it remains in the action; a thread that went under the cover is deliberately dropped.
func (c *contentList) selectedIDs() []int64 {
	ids := make([]int64, 0, len(c.selected))
	end := len(c.postings)
	if coveredFrom := c.coveredFrom(); coveredFrom >= 0 {
		end = coveredFrom
	}
	for rawIndex := range end {
		posting := c.postings[rawIndex]
		if _, exists := c.selected[posting.ID]; exists {
			ids = append(ids, posting.ID)
		}
	}
	return ids
}

func (c *contentList) clearSelected() {
	c.selected = nil
}

// indexedListMinWidth leaves room for the cursor/read marker, a two-digit index,
// useful subject text, and the date column. Narrower lists keep the compact status count
// but spend their scarce row width on message metadata.
const indexedListMinWidth = 48

func (c *contentList) showsIndices() bool {
	return c.width >= indexedListMinWidth && c.visibleCount() > 0
}

func (c *contentList) view() string {
	if len(c.postings) == 0 {
		return styleMuted.Render("  (empty)")
	}
	if c.limit.active() && c.visibleCount() == 0 {
		return styleMuted.Render("  (no loaded messages match limit)")
	}

	var b strings.Builder
	rendered := 0
	end := min(c.scrollOff+c.visibleItemsFrom(c.scrollOff), c.visibleCount())

	cursorMarker, cursorText := cursorStyles()
	selectedGap := selectionStyle(lipgloss.NewStyle())
	unseenDot := lipgloss.NewStyle().Foreground(colorAlert).Bold(true)
	selectedMark := lipgloss.NewStyle().Foreground(colorPrimary).Bold(true)

	// Every row uses the same styles: bold bright subject, a bright date,
	// bold sender in the hyperlink color, and the excerpt in the faint
	// secondary style. Read state shows as the section a row sits in
	// ("Bubbled Up" / "New for You" / "Previously Seen") plus the alert dot;
	// the cursor row uses the accent foreground that the selection-background
	// contrast gate guarantees remains legible.
	subjectBase := lipgloss.NewStyle().Foreground(colorBright).Bold(true)
	dateBase := lipgloss.NewStyle().Foreground(colorBright)
	senderBase := lipgloss.NewStyle().Foreground(colorLink).Bold(true)
	excerptBase := styleMuted

	// The date gets its own right-hand column, as in the HEY web app. Both
	// lines of a row stop before the column, so the right edge stays clean.
	dateCol := 0
	for position := c.scrollOff; position < end; position++ {
		posting := c.visiblePosting(position)
		dateCol = max(dateCol, lipgloss.Width(formatDisplayDate(posting.CreatedAt)))
	}
	indexWidth := 0
	if c.showsIndices() {
		indexWidth = len(fmt.Sprintf("%d", c.visibleCount())) + 2
	}
	prefixWidth := 4 + indexWidth // "│ ● 12  " or "    " when indices are hidden
	textWidth := max(c.width-prefixWidth-2-dateCol, 10)

	for position := c.scrollOff; position < end; position++ {
		p := *c.visiblePosting(position)
		isCursor := position == c.cursor
		if label := c.sectionLabelAt(position); label != "" {
			if c.cover != coverNone && sectionOf(p) == sectionPreviouslySeen {
				fmt.Fprintln(&b, hintedSectionHeader(label, "v to cover", c.width))
			} else {
				fmt.Fprintln(&b, sectionHeader(label, c.width))
			}
			rendered++
		}

		// The cursor text takes the accent foreground that applyTheme checked
		// against the selection background. Gaps keep only the background so the
		// two lines read as one highlighted row.
		emphasize := func(base lipgloss.Style) lipgloss.Style {
			if isCursor {
				return cursorText
			}
			return base
		}
		gapStyle, dot, mark := lipgloss.NewStyle(), unseenDot, selectedMark
		if isCursor {
			gapStyle, dot, mark = selectedGap, selectionStyle(unseenDot), selectionStyle(selectedMark)
		}

		// Line 1: [│] [●] [index] Subject (count)        Nov 24, 2025
		// The cursor shows only as the bar on the left; the row keeps its
		// seen/unseen colors.
		var line1 strings.Builder
		if isCursor {
			line1.WriteString(cursorMarker.Render("│") + gapStyle.Render(" "))
		} else {
			line1.WriteString("  ")
		}
		if _, isSelected := c.selected[p.ID]; isSelected {
			line1.WriteString(mark.Render("✓") + gapStyle.Render(" "))
		} else if !p.Seen && !c.hideSeenState {
			line1.WriteString(dot.Render("●") + gapStyle.Render(" "))
		} else {
			line1.WriteString(gapStyle.Render("  "))
		}
		if indexWidth > 0 {
			index := fmt.Sprintf("%*d  ", indexWidth-2, position+1)
			line1.WriteString(emphasize(styleMuted).Render(index))
		}

		// Subject: Posting.Name is the thread title, Summary is the last message excerpt
		subject := p.Name
		if subject == "" {
			subject = p.Summary
		}
		if subject == "" {
			subject = p.Creator.Name
		}
		if p.Muted {
			subject = "[Ignored] " + subject
		}
		if p.VisibleEntryCount > 1 {
			subject += fmt.Sprintf(" (%d)", p.VisibleEntryCount)
		}

		date := formatDisplayDate(p.CreatedAt)
		subject = truncateToWidth(subject, textWidth)
		// Pad through the gap and right-align the date within its column.
		gap := max(textWidth-displayWidth(subject)+2+dateCol-lipgloss.Width(date), 1)

		line1.WriteString(emphasize(subjectBase).Render(subject))
		line1.WriteString(gapStyle.Render(strings.Repeat(" ", gap)))
		line1.WriteString(emphasize(dateBase).Render(date))

		// Line 2: [│]     extension@ Creator Name — excerpt...
		// Indented two columns past the subject, as in The Screener.
		var line2 strings.Builder
		if isCursor {
			line2.WriteString(cursorMarker.Render("│") + gapStyle.Render("     "))
		} else {
			line2.WriteString("      ")
		}
		if indexWidth > 0 {
			line2.WriteString(gapStyle.Render(strings.Repeat(" ", indexWidth)))
		}

		name := p.Creator.Name
		if p.AlternativeSenderName != "" {
			name = p.AlternativeSenderName
		}
		if name == "" {
			name = p.Creator.EmailAddress
		}

		// Build: [labels] [extension@] Creator Name — Summary excerpt
		sender := name
		if len(p.Extenzions) > 0 {
			sender = p.Extenzions[0].Name + "@ " + name
		}

		badgeStyle := lipgloss.NewStyle().Foreground(colorPrimary)
		if isCursor {
			badgeStyle = selectionStyle(badgeStyle.Bold(true))
		}
		badges, badgeWidth := renderLabelBadges(p.Folders, listLabelBadgeWidth(textWidth), badgeStyle)
		metadataWidth := textWidth
		if badges != "" {
			line2.WriteString(badges)
			line2.WriteString(gapStyle.Render(" "))
			metadataWidth = max(textWidth-badgeWidth-1, 1)
		}

		// Summary is the last message excerpt — always show it when labels and sender leave room.
		var excerpt string
		if p.Summary != "" && p.Summary != p.Name {
			excerpt = " — " + p.Summary
		}

		detailWidth := max(metadataWidth-2, 1) // the indent narrows the second line
		if displayWidth(sender) > detailWidth {
			sender = truncateToWidth(sender, detailWidth)
			excerpt = ""
		} else {
			excerpt = truncateToWidth(excerpt, detailWidth-displayWidth(sender))
		}

		line2.WriteString(emphasize(senderBase).Render(sender))
		line2.WriteString(emphasize(excerptBase).Render(excerpt))
		if isCursor {
			// Pad to the full row width so the selection background also
			// covers the space under the date.
			metadataUsed := displayWidth(sender) + displayWidth(excerpt)
			if badges != "" {
				metadataUsed += badgeWidth + 1
			}
			pad := c.width - 6 - indexWidth - metadataUsed
			if pad > 0 {
				line2.WriteString(gapStyle.Render(strings.Repeat(" ", pad)))
			}
		}

		fmt.Fprintln(&b, line1.String())
		fmt.Fprintln(&b, line2.String())
		rendered += 2
	}

	if from := c.coveredFrom(); from >= 0 {
		b.WriteString(c.coverView(len(c.postings)-from, rendered))
	}
	return b.String()
}

// coverView is the lid over Previously Seen: its divider, saying how much is
// under there and how to look, and then a stable block of art at the bottom.
// The threads themselves are not rendered at all — that is the whole point of a cover.
func (c *contentList) coverView(hidden, rowsUsed int) string {
	hint := fmt.Sprintf("%d hidden · v to peek", hidden)
	if c.coverSearching && hidden == 0 {
		hint = "finding Previously Seen…"
	}
	header := coverHeader(sectionPreviouslySeen.label(), hint, c.width)

	rows := c.coverRows()
	if rows < coverMinRows {
		return header
	}
	padding := max(c.listHeight()-rowsUsed, 0)
	return strings.Repeat("\n", padding) + header + "\n" + c.coverArt.view(c.cover, c.width, rows)
}

// sectionHeader renders a list section label with a rule filling the rest
// of the width: "New for You ──────────".
func sectionHeader(label string, width int) string {
	s := lipgloss.NewStyle().Foreground(colorChrome).Bold(true).Render(label)
	if fill := width - lipgloss.Width(label) - 3; fill > 0 {
		s += " " + lipgloss.NewStyle().Foreground(colorChrome).Render(strings.Repeat("─", fill))
	}
	return s
}

// hintedSectionHeader is a section label with a hint on its right, where the HEY web
// app puts a section's buttons: "Previously Seen ──── 34 hidden · v to peek", or
// "Habits ──── b to manage".
func coverHeader(label, hint string, width int) string {
	rule := lipgloss.NewStyle().Foreground(colorChrome)
	fill := width - lipgloss.Width(label) - lipgloss.Width(hint) - 4
	if fill < 1 {
		return sectionHeader(label, width)
	}
	return rule.Bold(true).Render(label) + " " +
		rule.Render(strings.Repeat("─", fill)) + " " +
		styleMuted.Render(hint)
}

func hintedSectionHeader(label, hint string, width int) string {
	rule := lipgloss.NewStyle().Foreground(colorChrome)
	fill := width - lipgloss.Width(label) - lipgloss.Width(hint) - 4
	if fill < 1 {
		return sectionHeader(label, width)
	}
	return rule.Bold(true).Render(label) + " " +
		rule.Render(strings.Repeat("─", fill)) + " " +
		styleMuted.Render(hint)
}

// truncateToWidth trims s so its rendered width fits in w cells, appending
// "..." when anything was cut. Returns "" when w cannot hold the ellipsis.
func truncateToWidth(s string, w int) string {
	if displayWidth(s) <= w {
		return s
	}
	if w <= 3 {
		return ""
	}
	return fitGraphemes(s, w-3) + "..."
}

// fitGraphemes keeps whole grapheme clusters from the front of s until the next one
// would not fit in width cells, so a cut never lands inside an emoji sequence or
// between a base letter and its combining marks.
func fitGraphemes(s string, width int) string {
	var b strings.Builder
	for s != "" {
		cluster, clusterWidth := firstCluster(s)
		if cluster == "" || clusterWidth > width {
			break
		}
		b.WriteString(cluster)
		width -= clusterWidth
		s = s[len(cluster):]
	}
	return b.String()
}
