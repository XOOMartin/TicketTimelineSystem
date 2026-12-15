package excel

import (
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"crud_app/internal/application"
	"crud_app/internal/domain/calendar"
	"crud_app/internal/domain/project"
	"crud_app/internal/domain/report"
	"crud_app/internal/domain/worklog"
)

// The team sheet: everyone's tickets laid out, coloured and formatted like
// the team's Ticket_Progress_Timeline spreadsheet. The Summary (formulas
// over the member tabs), the BlackBox task allocation, the SPinno
// parent/child timeline and its task allocation, the Guide, then one tab per
// user.

const (
	summaryTab     = "Summary"
	blackBoxTasks  = "Blackbox Ticket Allocation"
	spinnoTab      = "SPinno Ticket Timeline"
	spinnoTasksTab = "SPinno Ticket Allocation"
	guideTab       = "Guide"

	// A member tab's first ticket row, how far its rows are made ready (with
	// the Total Hours formula, dropdowns and colours) for tickets added by
	// hand, and how far the Summary's formulas look
	memberFirstRow = 4
	memberReadyRow = 500
	memberLastRow  = 1000

	// Hours as Excel durations: "2 h 30 m", a zero as "-" where shown
	durationFmt     = `[h]" h "mm" m"`
	durationDashFmt = `[h]" h "mm" m";;\-`
	// The row of a project's total in the Summary: cells shown as "0.00 hrs"
	nameFmt = `0.00" hrs";;\-`

	// Borders: the light grey of the tables, and black
	grey  = "BFBFBF"
	black = "000000"
)

// The sheet's statuses, in its dropdown's order
var sheetStatuses = []string{"Not Started", "In Progress", "For Review", "Review Back", "Done", "On Hold"}

// The SPinno allocation's own status and PR status choices, as in the team's
// sheet, after the app's
var (
	spinnoTaskStatuses = append(append([]string{}, sheetStatuses...), "Review (Cho-san)", "Review (Sir Jerwine)")
	spinnoPRStatuses   = []string{"Not Started", "In Progress", "Review (Sir Jerwine)", "Merged", "Deployed", "Review (Cho-san)"}
)

// Each SPinno repo's GitHub issues, which the ticket numbers link to
var spinnoIssues = map[project.Repo]string{
	project.RepoSpec: "https://github.com/SPinnoDeveloper/spinno-next-spec/issues/",
	project.RepoWeb:  "https://github.com/SPinnoDeveloper/spinno-next-web/issues/",
}

// ticketURL is the ticket's GitHub issue, "" when not known
func ticketURL(k worklog.TicketKey) string {
	if k.Project != project.SPinno || spinnoIssues[k.Repo] == "" {
		return ""
	}
	return spinnoIssues[k.Repo] + k.Number
}

// Colours of each project's Summary table: its header, the header over the
// phases, its heading, its members' rows, and its total row (fill, text)
type palette struct {
	header, phaseHeader, heading, rowFill, totalFill, totalText string
}

var (
	blackBoxPalette = palette{"1E1E1E", "3F4248", "1E1E1E", "FFFFFF", "000000", "FFFFFF"}
	spinnoPalette   = palette{"3DB9C1", "2B8A90", "3DB9C1", "", "D8F1F3", "000000"}
	allPalette      = palette{"343A40", "343A40", "343A40", "FFFFFF", "343A40", "FFFFFF"}
)

func paletteOf(p project.Project) palette {
	if p == project.SPinno {
		return spinnoPalette
	}
	return blackBoxPalette
}

// ---- Column layout ---------------------------------------------------------------

// phaseColumns places a sheet's phase columns: n of them from column first.
// The columns before them stay put; the ones after move along with how many
// phases there are.
type phaseColumns struct {
	first, n int
}

// phase is the column of the i-th phase.
func (c phaseColumns) phase(i int) int { return c.first + i }

// last is the last phase's column.
func (c phaseColumns) last() int { return c.first + c.n - 1 }

// after is the column k places after the last phase: after(0) is the first
// column past the phases.
func (c phaseColumns) after(k int) int { return c.first + c.n + k }

// span is the phase cells of a row, e.g. "G4:L4".
func (c phaseColumns) span(row int) string {
	return ref(c.phase(0), row) + ":" + ref(c.last(), row)
}

// colSpan is the phase columns over rows from to to, e.g. "G4:L500".
func (c phaseColumns) colSpan(from, to int) string {
	return ref(c.phase(0), from) + ":" + ref(c.last(), to)
}

// widths lists the phase columns' widths: the built-in sheet's for the first
// len(base), extra for any more.
func (c phaseColumns) widths(base []float64, extra float64) []float64 {
	widths := make([]float64, c.n)
	for i := range widths {
		widths[i] = extra
		if i < len(base) {
			widths[i] = base[i]
		}
	}
	return widths
}

// The Summary: Member, Tickets, Done, the phases (from D), then Total Hours,
// Avg Hours / Ticket, Total Review-Backs and Avg Review-Backs / Ticket.
type summaryColumns struct{ phaseColumns }

func (c summaryColumns) totalHours() int { return c.after(0) }
func (c summaryColumns) avgHours() int   { return c.after(1) }
func (c summaryColumns) reviews() int    { return c.after(2) }
func (c summaryColumns) avgReviews() int { return c.after(3) }
func (c summaryColumns) lastCol() int    { return c.avgReviews() }

// The SPinno timeline: Ticket #, Label, Assignee (C to E), the phases (from
// F), then Total Hours and Total Review-Backs.
type spinnoColumns struct{ phaseColumns }

func (c spinnoColumns) totalHours() int { return c.after(0) }
func (c spinnoColumns) reviews() int    { return c.after(1) }

// A member's tab: the ticket's details (A to F), the phases (from G), then
// Review-Back Count, Total Hours and Remarks.
type memberColumns struct{ phaseColumns }

func (c memberColumns) reviews() int    { return c.after(0) }
func (c memberColumns) totalHours() int { return c.after(1) }
func (c memberColumns) remarks() int    { return c.after(2) }
func (c memberColumns) lastCol() int    { return c.remarks() }

// teamLayout is the phases in use and every sheet's columns around them,
// worked out once per export so all the sheets agree.
type teamLayout struct {
	phases  []worklog.Phase
	summary summaryColumns
	spinno  spinnoColumns
	member  memberColumns
}

func newTeamLayout(phases []worklog.Phase) teamLayout {
	n := len(phases)
	return teamLayout{
		phases:  phases,
		summary: summaryColumns{phaseColumns{first: 4, n: n}},
		spinno:  spinnoColumns{phaseColumns{first: 6, n: n}},
		member:  memberColumns{phaseColumns{first: 7, n: n}},
	}
}

// WriteTeamSheet writes the users' timelines as the team sheet. subtitle,
// shown under the Summary's title, says what it covers ("" for all time).
func WriteTeamSheet(w io.Writer, members []application.MemberTimeline, subtitle string) error {
	f := excelize.NewFile()
	st := &styler{f: f, ids: map[cellStyle]int{}}
	tabs := memberTabNames(members)
	spinno := spinnoFamilies(members)
	lay := newTeamLayout(worklog.Phases())

	if err := writeSummary(f, st, lay, members, tabs, subtitle); err != nil {
		return err
	}
	if err := writeBlackBoxTasks(f, st, members); err != nil {
		return err
	}
	if err := writeSPinnoTimeline(f, st, lay, members, spinno); err != nil {
		return err
	}
	if err := writeSPinnoTasks(f, st, members, spinno); err != nil {
		return err
	}
	if err := writeGuide(f, st, lay.phases); err != nil {
		return err
	}
	for i, m := range members {
		if err := writeMemberTab(f, st, lay, tabs[i], m); err != nil {
			return err
		}
	}
	// No values are stored with the formulas: Excel works them out on open
	if err := f.SetCalcProps(&excelize.CalcPropsOptions{FullCalcOnLoad: boolPtr(true)}); err != nil {
		return err
	}
	return save(f, w)
}

func boolPtr(b bool) *bool { return &b }

// ---- Styles -------------------------------------------------------------------

// cellStyle is one look of a cell; styler makes each look once.
type cellStyle struct {
	family    string // "" for Arial
	size      float64
	bold      bool
	italic    bool
	underline bool
	color     string // text colour, "" for the default
	fill      string // "" for none
	numFmt    string
	align     string // horizontal: "", "center", "left"
	vertical  string // "" for center
	wrap      bool
	border    string // colour of a thin border all round, "" for none
	total     bool   // a total row's border: thin sides, medium top, double bottom
}

type styler struct {
	f   *excelize.File
	ids map[cellStyle]int
}

func (s *styler) id(cs cellStyle) (int, error) {
	if id, ok := s.ids[cs]; ok {
		return id, nil
	}
	family, size := cs.family, cs.size
	if family == "" {
		family = "Arial"
	}
	if size == 0 {
		size = 10
		if family == "Calibri" {
			size = 11
		}
	}
	vertical := cs.vertical
	if vertical == "" {
		vertical = "center"
	}
	font := &excelize.Font{Family: family, Size: size, Bold: cs.bold, Italic: cs.italic, Color: cs.color}
	if cs.underline {
		font.Underline = "single"
	}
	style := &excelize.Style{
		Font:      font,
		Alignment: &excelize.Alignment{Horizontal: cs.align, Vertical: vertical, WrapText: cs.wrap},
	}
	if cs.fill != "" {
		style.Fill = excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{cs.fill}}
	}
	if cs.numFmt != "" {
		numFmt := cs.numFmt
		style.CustomNumFmt = &numFmt
	}
	switch {
	case cs.total:
		style.Border = []excelize.Border{
			{Type: "left", Color: black, Style: 1}, {Type: "right", Color: black, Style: 1},
			{Type: "top", Color: black, Style: 2}, {Type: "bottom", Color: black, Style: 6},
		}
	case cs.border != "":
		for _, side := range []string{"left", "top", "right", "bottom"} {
			style.Border = append(style.Border, excelize.Border{Type: side, Color: cs.border, Style: 1})
		}
	}
	id, err := s.f.NewStyle(style)
	if err != nil {
		return 0, err
	}
	s.ids[cs] = id
	return id, nil
}

// put writes a value (a string starting with "=" is a formula) and styles it.
func (s *styler) put(sheet, cell string, value any, cs cellStyle) error {
	if err := s.set(sheet, cell, value); err != nil {
		return err
	}
	return s.style(sheet, cell, cell, cs)
}

// set writes a value, or a formula, leaving the cell's look as it is.
func (s *styler) set(sheet, cell string, value any) error {
	if text, ok := value.(string); ok && strings.HasPrefix(text, "=") {
		return s.f.SetCellFormula(sheet, cell, text[1:])
	}
	if value == nil {
		return nil
	}
	return s.f.SetCellValue(sheet, cell, value)
}

func (s *styler) style(sheet, from, to string, cs cellStyle) error {
	id, err := s.id(cs)
	if err != nil {
		return err
	}
	return s.f.SetCellStyle(sheet, from, to, id)
}

// merge styles a run of cells alike (so the border goes all round), puts the
// value in the first and merges them.
func (s *styler) merge(sheet string, row, from, to int, value any, cs cellStyle) error {
	if err := s.style(sheet, ref(from, row), ref(to, row), cs); err != nil {
		return err
	}
	if err := s.set(sheet, ref(from, row), value); err != nil {
		return err
	}
	if to == from {
		return nil
	}
	return s.f.MergeCell(sheet, ref(from, row), ref(to, row))
}

// link makes the cell open url, "" for none.
func (s *styler) link(sheet, cell, url string) error {
	if url == "" {
		return nil
	}
	return s.f.SetCellHyperLink(sheet, cell, url, "External")
}

// setWidths sets column widths in characters, 0 leaving one as it is.
func setWidths(f *excelize.File, sheet string, widths []float64) error {
	for i, w := range widths {
		if w == 0 {
			continue
		}
		if err := f.SetColWidth(sheet, colName(i+1), colName(i+1), w); err != nil {
			return err
		}
	}
	return nil
}

func setHeights(f *excelize.File, sheet string, height float64, rows ...int) error {
	for _, r := range rows {
		if err := f.SetRowHeight(sheet, r, height); err != nil {
			return err
		}
	}
	return nil
}

func freeze(f *excelize.File, sheet string, cols, rows int) error {
	pane := "bottomRight"
	if cols == 0 {
		pane = "bottomLeft"
	}
	return f.SetPanes(sheet, &excelize.Panes{
		Freeze: true, XSplit: cols, YSplit: rows,
		TopLeftCell: ref(cols+1, rows+1), ActivePane: pane,
	})
}

func dropdown(f *excelize.File, sheet, sqref string, choices []string) error {
	if sqref == "" || len(choices) == 0 {
		return nil
	}
	dv := excelize.NewDataValidation(true)
	dv.SetSqref(sqref)
	if err := dv.SetDropList(choices); err != nil {
		return err
	}
	return f.AddDataValidation(sheet, dv)
}

// quoted is a sheet name as a formula names it: 'Name'!A1
func quoted(sheet string) string {
	return "'" + strings.ReplaceAll(sheet, "'", "''") + "'"
}

// memberTabNames names each user's tab after them: characters a sheet name
// can't have are dropped, and a second "Martin" gets "Martin (2)".
func memberTabNames(members []application.MemberTimeline) []string {
	taken := map[string]bool{}
	for _, name := range []string{summaryTab, blackBoxTasks, spinnoTab, spinnoTasksTab, guideTab} {
		taken[strings.ToLower(name)] = true
	}
	names := make([]string, len(members))
	for i, m := range members {
		base := strings.Map(func(r rune) rune {
			if strings.ContainsRune(`[]:*?/\`, r) {
				return -1
			}
			return r
		}, strings.TrimSpace(m.User.ShortName()))
		base = strings.Trim(base, "'")
		if base == "" {
			base = "Member"
		}
		name := truncate(base, 31)
		for n := 2; taken[strings.ToLower(name)]; n++ {
			suffix := fmt.Sprintf(" (%d)", n)
			name = truncate(base, 31-len([]rune(suffix))) + suffix
		}
		taken[strings.ToLower(name)] = true
		names[i] = name
	}
	return names
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// excelDate is a day ("2026-11-03") as an Excel date number, nil for none.
// A number, not a time, so the cell keeps its yyyy-mm-dd format.
func excelDate(day string) any {
	d, err := time.Parse(calendar.DayLayout, day)
	if err != nil {
		return nil
	}
	return d.Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Hours() / 24
}

// duration is hours as an Excel duration (days), to the minute.
func duration(hours float64) float64 {
	return math.Round(hours*60) / (24 * 60)
}

// sheetStatus is a ticket's status as the sheet's dropdown names it.
func sheetStatus(t report.TicketRow) string {
	switch t.Status {
	case worklog.StatusNotStarted:
		return "Not Started"
	case worklog.StatusWaiting:
		return "For Review"
	case worklog.StatusBlocked:
		return "On Hold"
	case worklog.StatusDone:
		return "Done"
	}
	if t.ReviewBacks > 0 {
		return "Review Back"
	}
	return "In Progress"
}

// ticketID is the Ticket ID the sheet shows: "#3287", or "Spec#181",
// "Web#3759" and "Backend#120" for SPinno.
func ticketID(k worklog.TicketKey) string {
	if k.Repo == "" {
		return "#" + k.Number
	}
	repo := string(k.Repo)
	return strings.ToUpper(repo[:1]) + repo[1:] + "#" + k.Number
}

// ticketNumber is the Ticket ID a member's tab shows: the number alone,
// as a number (3287), or as written if it isn't one.
func ticketNumber(k worklog.TicketKey) any {
	if n, err := strconv.Atoi(k.Number); err == nil {
		return n
	}
	return k.Number
}

// isParentTicket: a SPinno ticket with no type, which tickets go under: a
// spec, or a backend or web ticket made a parent by dragging
func isParentTicket(t report.TicketRow) bool {
	return t.Ticket.Repo.HasParent() && t.Type == "" && (t.Ticket.Repo == project.RepoSpec || t.MadeParent)
}

// byNumber orders ticket numbers as numbers: 99 before 120.
func byNumber(a, b string) bool {
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

// ---- Summary -----------------------------------------------------------------

func writeSummary(f *excelize.File, st *styler, lay teamLayout, members []application.MemberTimeline, tabs []string, subtitle string) error {
	sh := summaryTab
	cols := lay.summary
	widths := []float64{32.4, 9, 8}
	widths = append(widths, cols.widths([]float64{13, 14, 15, 16.7, 10, 15.3}, 15)...)
	widths = append(widths, 11, 0, 14.6, 14.9)
	if err := newTab(f, sh); err != nil {
		return err
	}
	if err := setWidths(f, sh, widths); err != nil {
		return err
	}
	if err := st.put(sh, "A1", "Team Ticket Timeline — Summary", cellStyle{size: 22, bold: true, color: "212529", vertical: "bottom"}); err != nil {
		return err
	}
	if subtitle != "" {
		if err := st.put(sh, "A2", subtitle, cellStyle{italic: true, color: "7F7F7F", vertical: "bottom"}); err != nil {
			return err
		}
	}
	if err := freeze(f, sh, 0, 3); err != nil {
		return err
	}

	row := 4
	totals := map[project.Project]int{} // each project's total row
	for _, p := range project.All() {
		var rows []int
		pal := paletteOf(p)
		if err := st.put(sh, ref(1, row), p.String()+" Project", cellStyle{size: 12, bold: true, color: pal.heading, vertical: "bottom"}); err != nil {
			return err
		}
		row++
		if err := summaryHeader(f, st, lay, row, "Member", pal); err != nil {
			return err
		}
		row++
		// The project's team, and anyone else with tickets in it
		for i, m := range members {
			if m.User.Team() != p && !hasProject(m, p) {
				continue
			}
			if err := summaryMemberRow(st, lay, row, m.User.ShortName(), quoted(tabs[i]), p, pal.rowFill); err != nil {
				return err
			}
			rows = append(rows, row)
			row++
		}
		label := p.String() + " TOTAL"
		if p == project.BlackBox {
			label = "BLACKBOX TOTAL"
		}
		sum := func(col int) string {
			if len(rows) == 0 {
				return "=0"
			}
			return fmt.Sprintf("=SUM(%s:%s)", ref(col, rows[0]), ref(col, rows[len(rows)-1]))
		}
		if err := summaryTotalRow(st, cols, row, label, sum, pal); err != nil {
			return err
		}
		totals[p] = row
		row += 3
	}

	// All Projects: each project's total, then the grand total
	if err := st.put(sh, ref(1, row), "All Projects", cellStyle{size: 12, bold: true, color: allPalette.heading, vertical: "bottom"}); err != nil {
		return err
	}
	row++
	if err := summaryHeader(f, st, lay, row, "Project", allPalette); err != nil {
		return err
	}
	row++
	first := row
	for _, p := range project.All() {
		total := totals[p]
		look := cellStyle{bold: true, color: "1E1E1E", fill: "FFFFFF", border: grey, vertical: "bottom", numFmt: nameFmt}
		if err := st.put(sh, ref(1, row), p.String(), look); err != nil {
			return err
		}
		for col := 2; col <= cols.lastCol(); col++ {
			value := fmt.Sprintf("=%s", ref(col, total))
			if cols.isRatio(col) {
				value = ratio(row, col)
			}
			if err := st.put(sh, ref(col, row), value, cols.cell(col, cellStyle{color: "000000", fill: "FFFFFF"})); err != nil {
				return err
			}
		}
		row++
	}
	last := row - 1
	sum := func(col int) string { return fmt.Sprintf("=SUM(%s:%s)", ref(col, first), ref(col, last)) }
	return summaryTotalRow(st, cols, row, "GRAND TOTAL", sum, allPalette)
}

// summaryHeader: the first column's name, Tickets and Done, the phases,
// then the totals and averages
func summaryHeader(f *excelize.File, st *styler, lay teamLayout, row int, first string, pal palette) error {
	cols := lay.summary
	names := []string{first, "Tickets", "Done"}
	for _, ph := range lay.phases {
		names = append(names, ph.Label())
	}
	names = append(names, "Total Hours", "Avg Hours / Ticket", "Total Review-Backs", "Avg Review-Backs / Ticket")
	for i, name := range names {
		col := i + 1
		fill := pal.header
		if col >= cols.phase(0) && col <= cols.last() {
			fill = pal.phaseHeader
		}
		cs := cellStyle{bold: true, color: "FFFFFF", fill: fill, align: "center", wrap: true, border: grey}
		if err := st.put(summaryTab, ref(col, row), name, cs); err != nil {
			return err
		}
	}
	return f.SetRowHeight(summaryTab, row, 45)
}

// cell styles a Summary number: counts as whole numbers, hours as
// durations, average review-backs to two places.
func (c summaryColumns) cell(col int, cs cellStyle) cellStyle {
	if !cs.total {
		cs.border = grey
	}
	cs.vertical = "bottom"
	switch {
	case col == 2 || col == 3 || col == c.reviews():
		cs.numFmt = "0"
	case col == c.avgReviews():
		cs.numFmt = "0.00"
	default:
		cs.numFmt = durationDashFmt
	}
	return cs
}

// isRatio: the column is an average per ticket, worked out in its own row
func (c summaryColumns) isRatio(col int) bool {
	return col == c.avgHours() || col == c.avgReviews()
}

// ratio: average hours or review-backs per ticket, the column before col
// over the tickets (column B)
func ratio(row, col int) string {
	return fmt.Sprintf("=IF(%s=0,0,%s/%s)", ref(2, row), ref(col-1, row), ref(2, row))
}

// hasProject: the member has a ticket in the project
func hasProject(m application.MemberTimeline, p project.Project) bool {
	for _, t := range m.Tickets {
		if t.Ticket.Project == p {
			return true
		}
	}
	return false
}

// summaryMemberRow adds up the member's tickets in project p only, by their
// tab's Project column, so a ticket counts in its own project's table.
func summaryMemberRow(st *styler, lay teamLayout, row int, name, tab string, p project.Project, fill string) error {
	cols, tabCols := lay.summary, lay.member
	// The member's first name, underlined as in the team's sheet. Not a
	// link to their tab: Google Sheets shows such a link as "#gid=…" in
	// place of the name.
	look := cellStyle{bold: true, underline: true, color: "000000", fill: fill, border: grey, vertical: "bottom", numFmt: nameFmt}
	if err := st.put(summaryTab, ref(1, row), name, look); err != nil {
		return err
	}
	rng := func(col string) string {
		return fmt.Sprintf("%s!%s%d:%s%d", tab, col, memberFirstRow, col, memberLastRow)
	}
	sumIf := func(col string) string {
		return fmt.Sprintf(`=SUMIF(%s,"%s",%s)`, rng("A"), p, rng(col))
	}
	values := []string{
		fmt.Sprintf(`=COUNTIF(%s,"%s")`, rng("A"), p),
		fmt.Sprintf(`=COUNTIFS(%s,"%s",%s,"Done")`, rng("A"), p, rng("D")),
	}
	for i := range lay.phases {
		values = append(values, sumIf(colName(tabCols.phase(i))))
	}
	values = append(values,
		"=SUM("+cols.span(row)+")",
		ratio(row, cols.avgHours()),
		sumIf(colName(tabCols.reviews())),
		ratio(row, cols.avgReviews()),
	)
	for i, v := range values {
		col := i + 2
		// What comes from the member's tab is green; what's worked out here black
		color := "000000"
		if col <= cols.last() || col == cols.reviews() {
			color = "008000"
		}
		if err := st.put(summaryTab, ref(col, row), v, cols.cell(col, cellStyle{color: color, fill: fill})); err != nil {
			return err
		}
	}
	return nil
}

func summaryTotalRow(st *styler, cols summaryColumns, row int, label string, sum func(col int) string, pal palette) error {
	look := cellStyle{bold: true, color: pal.totalText, fill: pal.totalFill, total: true, vertical: "bottom"}
	name := look
	if pal == allPalette {
		name.numFmt = nameFmt
	}
	if err := st.put(summaryTab, ref(1, row), label, name); err != nil {
		return err
	}
	for col := 2; col <= cols.lastCol(); col++ {
		value := sum(col)
		if cols.isRatio(col) {
			value = ratio(row, col)
		}
		if err := st.put(summaryTab, ref(col, row), value, cols.cell(col, look)); err != nil {
			return err
		}
	}
	return nil
}

// ---- SPinno families ---------------------------------------------------------

// spinnoTicket is a SPinno ticket in the team's timeline, its time added up
// over everyone who has it.
type spinnoTicket struct {
	row       report.TicketRow
	assignees []string
	hours     map[worklog.Phase]float64
	reviews   int
	parent    bool
}

// spinnoFamily is a parent and the tickets under it, or (parent nil) one
// ticket under no parent.
type spinnoFamily struct {
	parent *spinnoTicket
	kids   []*spinnoTicket
}

// spinnoFamilies: tickets under no parent first, then each parent with its
// tickets, in ticket number order.
func spinnoFamilies(members []application.MemberTimeline) []spinnoFamily {
	tickets := map[worklog.TicketKey]*spinnoTicket{}
	for _, m := range members {
		for _, t := range m.Tickets {
			if t.Ticket.Project != project.SPinno {
				continue
			}
			s, ok := tickets[t.Ticket]
			if !ok {
				s = &spinnoTicket{row: t, hours: map[worklog.Phase]float64{}}
				tickets[t.Ticket] = s
			}
			s.assignees = append(s.assignees, m.User.ShortName())
			for ph, h := range t.PhaseHours {
				s.hours[ph] += h
			}
			s.reviews = max(s.reviews, t.ReviewBacks)
			s.parent = s.parent || isParentTicket(t)
		}
	}
	children := map[worklog.TicketKey][]*spinnoTicket{}
	var parents, alone []*spinnoTicket
	for _, s := range tickets {
		above, under := s.row.ParentKey()
		switch {
		case s.parent:
			parents = append(parents, s)
		case under:
			children[above] = append(children[above], s)
		default:
			alone = append(alone, s)
		}
	}
	// A parent only someone else has: its tickets still go under it
	for key := range children {
		if t, ok := tickets[key]; !ok || !t.parent {
			parents = append(parents, &spinnoTicket{row: report.TicketRow{Ticket: key}, hours: map[worklog.Phase]float64{}, parent: true})
		}
	}
	order := func(list []*spinnoTicket) {
		sort.Slice(list, func(i, j int) bool {
			a, b := list[i].row.Ticket, list[j].row.Ticket
			if a.Number != b.Number {
				return byNumber(a.Number, b.Number)
			}
			return a.Repo < b.Repo
		})
	}
	order(parents)
	order(alone)
	var families []spinnoFamily
	for _, s := range alone {
		families = append(families, spinnoFamily{kids: []*spinnoTicket{s}})
	}
	for _, p := range parents {
		kids := children[p.row.Ticket]
		order(kids)
		families = append(families, spinnoFamily{parent: p, kids: kids})
	}
	return families
}

// rowsOf lists the families' rows in order: each parent, then its tickets.
func rowsOf(families []spinnoFamily) []*spinnoTicket {
	var rows []*spinnoTicket
	for _, fam := range families {
		if fam.parent != nil {
			rows = append(rows, fam.parent)
		}
		rows = append(rows, fam.kids...)
	}
	return rows
}

func spinnoNames(members []application.MemberTimeline) []string {
	var names []string
	for _, m := range members {
		if m.User.Team() == project.SPinno {
			names = append(names, m.User.ShortName())
		}
	}
	return names
}

// ---- SPinno Ticket Timeline ----------------------------------------------------

func writeSPinnoTimeline(f *excelize.File, st *styler, lay teamLayout, members []application.MemberTimeline, families []spinnoFamily) error {
	sh := spinnoTab
	cols := lay.spinno
	widths := []float64{32.4, 14, 0, 9, 3.4}
	widths = append(widths, cols.widths([]float64{18, 16.7, 15.4, 19.1, 11, 18.9}, 16.7)...)
	widths = append(widths, 14.6)
	if err := newTab(f, sh); err != nil {
		return err
	}
	if err := setWidths(f, sh, widths); err != nil {
		return err
	}
	if err := st.put(sh, "A1", "Team Ticket Timeline — Summary", cellStyle{size: 22, bold: true, color: "212529", vertical: "bottom"}); err != nil {
		return err
	}
	if err := st.put(sh, "A3", "SPinno Project", cellStyle{size: 17, bold: true, color: "3DB9C1", fill: "ECECEE", vertical: "bottom"}); err != nil {
		return err
	}
	if err := setHeights(f, sh, 23.25, 1, 2, 3); err != nil {
		return err
	}
	if err := freeze(f, sh, 0, 1); err != nil {
		return err
	}

	// Header
	head := func(fill string) cellStyle {
		return cellStyle{bold: true, color: "FFFFFF", fill: fill, align: "center", wrap: true, border: black}
	}
	if err := st.put(sh, "A4", "Ticket #", head("3DB9C1")); err != nil {
		return err
	}
	if err := st.put(sh, "B4", "Label", head("3DB9C1")); err != nil {
		return err
	}
	if err := st.merge(sh, 4, 3, 5, "Assignee", head("3DB9C1")); err != nil {
		return err
	}
	for i, ph := range lay.phases {
		if err := st.put(sh, ref(cols.phase(i), 4), ph.Label(), head("2B8A90")); err != nil {
			return err
		}
	}
	if err := st.put(sh, ref(cols.totalHours(), 4), "Total Hours", head("3DB9C1")); err != nil {
		return err
	}
	if err := st.put(sh, ref(cols.reviews(), 4), "Total Review-Backs", head("3DB9C1")); err != nil {
		return err
	}
	if err := f.SetRowHeight(sh, 4, 45); err != nil {
		return err
	}

	row := 5
	first := row
	var parentRows, childRows []string
	for _, fam := range families {
		if fam.parent != nil {
			if err := spinnoParentRow(st, lay, row, fam.parent, len(fam.kids)); err != nil {
				return err
			}
			parentRows = append(parentRows, fmt.Sprintf("B%d", row))
			row++
		}
		for _, k := range fam.kids {
			if err := spinnoChildRow(st, lay, row, k); err != nil {
				return err
			}
			childRows = append(childRows, fmt.Sprintf("B%d", row))
			row++
		}
	}
	last := row - 1

	// The total, right under the last ticket however many there are: every
	// child (a parent's row is its children's); 0 with no tickets
	look := cellStyle{bold: true, fill: "D8F1F3", total: true, vertical: "bottom"}
	if err := st.put(sh, ref(1, row), "SPinno TOTAL", look); err != nil {
		return err
	}
	if err := st.style(sh, ref(2, row), ref(5, row), look); err != nil {
		return err
	}
	// Hours (the phases and Total Hours), then the review-backs, so the row
	// is boxed in to the table's last column
	for col := cols.phase(0); col <= cols.reviews(); col++ {
		cs := look
		cs.numFmt = durationFmt
		if col == cols.reviews() {
			cs.numFmt = "0"
		}
		value := "=0"
		if last >= first {
			value = fmt.Sprintf(`=SUMIF($B$%d:$B$%d,"Child",%s:%s)`, first, last, ref(col, first), ref(col, last))
		}
		if err := st.put(sh, ref(col, row), value, cs); err != nil {
			return err
		}
	}
	if err := f.SetRowHeight(sh, row, 23.25); err != nil {
		return err
	}

	// Dropdowns, as in the team's sheet
	if err := dropdown(f, sh, strings.Join(parentRows, " "), []string{"Epic", "Child", "Parent"}); err != nil {
		return err
	}
	if err := dropdown(f, sh, strings.Join(childRows, " "), []string{"Epic", "Child"}); err != nil {
		return err
	}
	if last >= first {
		return dropdown(f, sh, fmt.Sprintf("C%d:C%d", first, last), spinnoNames(members))
	}
	return nil
}

// spinnoTicketCells writes a row's ticket (a link), label and assignees (C
// to E). look is the row's colours.
func spinnoTicketCells(st *styler, row int, s *spinnoTicket, label string, look cellStyle) error {
	sh := spinnoTab
	id := look
	id.family, id.size, id.bold, id.underline, id.align, id.wrap, id.border = "Calibri", 12, true, true, "center", true, black
	if err := st.put(sh, ref(1, row), ticketID(s.row.Ticket), id); err != nil {
		return err
	}
	if err := st.link(sh, ref(1, row), ticketURL(s.row.Ticket)); err != nil {
		return err
	}
	// The label and assignees: plain on a child's row; white on a parent's
	// black row, where the name is black too, as in the team's sheet
	plain := cellStyle{family: "Calibri", align: "center", border: black}
	if label == "Parent" {
		plain.color, plain.fill = "FFFFFF", "000000"
	}
	if err := st.put(sh, ref(2, row), label, plain); err != nil {
		return err
	}
	who := plain
	who.bold = true
	if label == "Parent" {
		who.color = "000000"
	}
	if err := st.merge(sh, row, 3, 5, strings.Join(s.assignees, ", "), who); err != nil {
		return err
	}
	return st.f.SetRowHeight(sh, row, 23.25)
}

func spinnoChildRow(st *styler, lay teamLayout, row int, s *spinnoTicket) error {
	cols := lay.spinno
	if err := spinnoTicketCells(st, row, s, "Child", cellStyle{color: "0000FF", fill: "FFFFFF"}); err != nil {
		return err
	}
	hours := cellStyle{size: 11, color: "008000", align: "center", numFmt: durationFmt, border: black}
	for i, ph := range lay.phases {
		var value any = "-"
		if h := s.hours[ph]; h > 0 {
			value = duration(h)
		}
		if err := st.put(spinnoTab, ref(cols.phase(i), row), value, hours); err != nil {
			return err
		}
	}
	span := cols.span(row)
	total := fmt.Sprintf(`=IF(COUNT(%s)=0,"-",SUM(%s))`, span, span)
	if err := st.put(spinnoTab, ref(cols.totalHours(), row), total, hours); err != nil {
		return err
	}
	reviews := hours
	reviews.numFmt = ""
	return st.put(spinnoTab, ref(cols.reviews(), row), s.reviews, reviews)
}

// spinnoParentRow: its columns add up the kids' rows just below it, plus
// any time of its own (logged while it was a child)
func spinnoParentRow(st *styler, lay teamLayout, row int, s *spinnoTicket, kids int) error {
	cols := lay.spinno
	if err := spinnoTicketCells(st, row, s, "Parent", cellStyle{color: "FFFFFF", fill: "000000"}); err != nil {
		return err
	}
	hours := cellStyle{size: 11, color: "FFFFFF", fill: "000000", align: "center", numFmt: durationFmt, border: black}
	sumKids := func(col int) string {
		if kids == 0 {
			return "0"
		}
		return fmt.Sprintf("SUM(%s:%s)", ref(col, row+1), ref(col, row+kids))
	}
	for i, ph := range lay.phases {
		col := cols.phase(i)
		value := "=" + sumKids(col)
		if own := duration(s.hours[ph]); own > 0 {
			value = fmt.Sprintf("=%s+%s", sumKids(col), trimFloat(own))
		}
		if err := st.put(spinnoTab, ref(col, row), value, hours); err != nil {
			return err
		}
	}
	span := cols.span(row)
	total := fmt.Sprintf(`=IF(COUNT(%s)=0,"",SUM(%s))`, span, span)
	if err := st.put(spinnoTab, ref(cols.totalHours(), row), total, hours); err != nil {
		return err
	}
	reviews := hours
	reviews.numFmt = ""
	return st.put(spinnoTab, ref(cols.reviews(), row), fmt.Sprintf("=%s+%d", sumKids(cols.reviews()), s.reviews), reviews)
}

func trimFloat(v float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.10f", v), "0"), ".")
}

// ---- Allocation of task --------------------------------------------------------

// allocationTitle: "ALLOCATION OF TASK" across the table, boxed
func allocationTitle(st *styler, sheet string, to int, height float64) error {
	look := cellStyle{size: 16, bold: true, color: "343A40", align: "center", border: black}
	if err := st.merge(sheet, 1, 1, to, "ALLOCATION OF TASK", look); err != nil {
		return err
	}
	return st.f.SetRowHeight(sheet, 1, height)
}

// writeBlackBoxTasks: each BlackBox ticket and who it's assigned to. Who
// assigned it isn't kept by the app, so Assignee is left to fill in.
func writeBlackBoxTasks(f *excelize.File, st *styler, members []application.MemberTimeline) error {
	sh := blackBoxTasks
	if err := newTab(f, sh); err != nil {
		return err
	}
	if err := setWidths(f, sh, []float64{32.4, 9, 8, 0, 23.4, 24, 13, 14, 15, 16.7}); err != nil {
		return err
	}
	if err := allocationTitle(st, sh, 10, 35.25); err != nil {
		return err
	}
	if err := st.merge(sh, 2, 1, 10, "BlackBox", cellStyle{size: 12, bold: true, color: "FFFFFF", fill: "000000", border: black}); err != nil {
		return err
	}
	if err := f.SetRowHeight(sh, 2, 35.25); err != nil {
		return err
	}
	head := cellStyle{bold: true, color: "000000", fill: "EFEFEF", align: "center", wrap: true, border: black}
	for _, h := range []struct {
		from, to int
		name     string
	}{{1, 4, "Task"}, {5, 5, "Assignee"}, {6, 6, "Status"}, {7, 10, "Assigned To"}} {
		if err := st.merge(sh, 3, h.from, h.to, h.name, head); err != nil {
			return err
		}
	}

	row := 4
	look := cellStyle{bold: true, color: "1E1E1E", fill: "FFFFFF", border: black, wrap: true}
	for _, m := range members {
		for _, t := range m.Tickets {
			if t.Ticket.Project != project.BlackBox {
				continue
			}
			task := ticketID(t.Ticket)
			if t.Title != "" {
				task += " " + t.Title
			}
			for _, c := range []struct {
				from, to int
				value    any
			}{{1, 4, task}, {5, 5, nil}, {6, 6, sheetStatus(t)}, {7, 10, m.User.ShortName()}} {
				if err := st.merge(sh, row, c.from, c.to, c.value, look); err != nil {
					return err
				}
			}
			if err := f.SetRowHeight(sh, row, 26.25); err != nil {
				return err
			}
			row++
		}
	}
	if row == 4 {
		return nil
	}
	return dropdown(f, sh, fmt.Sprintf("F4:F%d", row-1), sheetStatuses)
}

// writeSPinnoTasks: the SPinno families again, with each ticket's task and
// who it's assigned to. PRs aren't kept by the app: PR and PR Status are
// left to fill in.
func writeSPinnoTasks(f *excelize.File, st *styler, members []application.MemberTimeline, families []spinnoFamily) error {
	sh := spinnoTasksTab
	if err := newTab(f, sh); err != nil {
		return err
	}
	if err := setWidths(f, sh, []float64{19.1, 13.1, 9, 8, 0, 37.6, 26.3, 14, 23, 16.7, 10, 3.9}); err != nil {
		return err
	}
	if err := allocationTitle(st, sh, 12, 27.75); err != nil {
		return err
	}
	if err := st.style(sh, "A2", "J2", cellStyle{family: "Calibri"}); err != nil {
		return err
	}
	if err := f.MergeCell(sh, "B2", "J2"); err != nil {
		return err
	}
	if err := st.merge(sh, 3, 1, 12, "SPinno", cellStyle{size: 12, bold: true, color: "FFFFFF", fill: "3DB9C1", border: black}); err != nil {
		return err
	}
	head := cellStyle{bold: true, color: "000000", fill: "D8F1F3", align: "center", wrap: true, border: black}
	calibriHead := cellStyle{family: "Calibri", bold: true, fill: "D8F1F3", align: "center", border: black}
	for _, h := range []struct {
		from, to int
		name     string
		look     cellStyle
	}{
		{1, 1, "Ticket #", head}, {2, 2, "Label", head}, {3, 6, "Task", head}, {7, 7, "Status", head},
		{8, 8, "PR", calibriHead}, {9, 9, "PR Status", calibriHead}, {10, 12, "Assigned To", calibriHead},
	} {
		if err := st.merge(sh, 4, h.from, h.to, h.name, h.look); err != nil {
			return err
		}
	}
	if err := setHeights(f, sh, 27.75, 2, 3, 4); err != nil {
		return err
	}

	row := 5
	var parentRows, childRows []string
	for _, s := range rowsOf(families) {
		// Parent rows are shaded grey, as in the team's sheet
		shade := ""
		label := "Child"
		if s.parent {
			shade, label = "F3F3F3", "Parent"
		}
		idFill := shade
		if idFill == "" {
			idFill = "FFFFFF"
		}
		id := cellStyle{family: "Calibri", size: 12, bold: true, underline: true, color: "0000FF", fill: idFill, align: "center", wrap: true, border: black}
		if err := st.put(sh, ref(1, row), ticketID(s.row.Ticket), id); err != nil {
			return err
		}
		if err := st.link(sh, ref(1, row), ticketURL(s.row.Ticket)); err != nil {
			return err
		}
		calibri := cellStyle{family: "Calibri", fill: shade, border: black}
		if err := st.put(sh, ref(2, row), label, calibri); err != nil {
			return err
		}
		task := cellStyle{family: "Calibri", size: 12, color: "000000", fill: shade, wrap: true, border: black}
		if err := st.merge(sh, row, 3, 6, s.row.Title, task); err != nil {
			return err
		}
		status := cellStyle{bold: true, color: "1E1E1E", fill: idFill, border: black}
		value := any(nil)
		if s.row.Status != "" {
			value = sheetStatus(s.row)
		}
		if err := st.put(sh, ref(7, row), value, status); err != nil {
			return err
		}
		pr := calibri
		pr.align = "center"
		if err := st.put(sh, ref(8, row), nil, pr); err != nil {
			return err
		}
		if err := st.put(sh, ref(9, row), nil, calibri); err != nil {
			return err
		}
		who := cellStyle{family: "Calibri", bold: true, align: "center", border: black}
		if err := st.merge(sh, row, 10, 12, strings.Join(s.assignees, ", "), who); err != nil {
			return err
		}
		if err := f.SetRowHeight(sh, row, 27.75); err != nil {
			return err
		}
		if s.parent {
			parentRows = append(parentRows, fmt.Sprintf("B%d", row))
		} else {
			childRows = append(childRows, fmt.Sprintf("B%d", row))
		}
		row++
	}
	if row == 5 {
		return nil
	}
	last := row - 1
	for _, dv := range []struct {
		sqref   string
		choices []string
	}{
		{strings.Join(parentRows, " "), []string{"Epic", "Child", "Parent"}},
		{strings.Join(childRows, " "), []string{"Epic", "Child"}},
		{fmt.Sprintf("G5:G%d", last), spinnoTaskStatuses},
		{fmt.Sprintf("I5:I%d", last), spinnoPRStatuses},
		{fmt.Sprintf("J5:J%d", last), spinnoNames(members)},
	} {
		if dv.sqref == "" {
			continue
		}
		if err := dropdown(f, sh, dv.sqref, dv.choices); err != nil {
			return err
		}
	}
	return nil
}

// ---- Guide -------------------------------------------------------------------

// guideStep is a line of the guide: what (bold when a step), then its
// explanation
type guideStep struct {
	label, text string
	bold        bool
}

// What the guide says of each built-in phase; an added phase gets its
// description (Hint)
var guidePhaseText = map[worklog.Phase]string{
	worklog.PhaseInvestigation: "Reading the spec, reproducing, investigating the issue.",
	worklog.PhaseConfirmation:  "Time spent confirming the approach / spec with SE or managers.",
	worklog.PhasePlanning:      "Planning the solution, spec updates before coding.",
	worklog.PhaseCoding:        "Actual coding work.",
	worklog.PhaseTesting:       "Self-testing / QA of your implementation.",
	worklog.PhaseReview:        "Total hours spent on fixes after review comments (all review-back rounds combined).",
}

// guideSteps: the steps, with a line for each phase in use
func guideSteps(phases []worklog.Phase) []guideStep {
	steps := []guideStep{
		{"1. Go to your own tab (your name).", "One row = one ticket. Fill the white cells only (Total Hours is shaded and fills itself in).", true},
		{"2. Ticket details", "Project, Ticket ID, Title, Status (dropdown), Start Date, End Date (yyyy-mm-dd).", true},
		{"3. Timeline — hours per phase", "Log hours (decimals OK, e.g. 1.5) under each phase. Leave blank / 0 if a phase didn't apply.", true},
	}
	for _, ph := range phases {
		text, ok := guidePhaseText[ph]
		if !ok {
			text = ph.Hint()
		}
		steps = append(steps, guideStep{"   " + ph.Label(), text, false})
	}
	return append(steps,
		guideStep{"4. Review-Back Count (#)", "HOW MANY TIMES the ticket was returned after review. 0 = approved first time. Turns red at 2+.", true},
		guideStep{"5. Total Hours", fmt.Sprintf("Auto-calculated = sum of all %d phases. Don't type here.", len(phases)), true},
		guideStep{"6. Summary tab", "Separate tables for BlackBox and SPinno, then an All Projects roll-up. Auto-totals per member: tickets, hours per phase, average hours per ticket, review-backs.", true},
		guideStep{"Adding a new member", "Right-click any member tab → Move or Copy → Create a copy, rename it, clear the rows, then add a row in the matching project table on the Summary tab (copy an existing member row and change the tab name in its formulas).", false},
	)
}

// The example row's hours for each built-in phase: its field name and
// value. An added phase shows by its short name at 0.
var guidePhaseExample = map[worklog.Phase][2]any{
	worklog.PhaseInvestigation: {"Spec/Inv", 2},
	worklog.PhaseConfirmation:  {"Confirm", 0.5},
	worklog.PhasePlanning:      {"Planning", 1.5},
	worklog.PhaseCoding:        {"Coding", 6},
	worklog.PhaseTesting:       {"Testing", 2},
	worklog.PhaseReview:        {"Review After", 1.5},
}

// guideExample: the example row under the steps, each field and its
// example value
func guideExample(phases []worklog.Phase) [][2]any {
	example := [][2]any{
		{"Project", "BlackBox"}, {"Ticket ID", "BB-1234"}, {"Title", "Fix login token refresh"},
		{"Status", "Done"}, {"Start", "2026-11-02"}, {"End", "2026-11-04"},
	}
	for _, ph := range phases {
		e, ok := guidePhaseExample[ph]
		if !ok {
			e = [2]any{ph.ShortLabel(), 0}
		}
		example = append(example, e)
	}
	return append(example,
		[2]any{"Review-Back #", "2   ← returned twice after review; the 1.5 hrs above covers both rework rounds"},
		[2]any{"Total Hrs", 13.5},
	)
}

func writeGuide(f *excelize.File, st *styler, phases []worklog.Phase) error {
	sh := guideTab
	if err := newTab(f, sh); err != nil {
		return err
	}
	if err := setWidths(f, sh, []float64{34, 90, 8.7}); err != nil {
		return err
	}
	if err := st.put(sh, "A1", "How to use this tracker", cellStyle{size: 14, bold: true, color: "212529", vertical: "top"}); err != nil {
		return err
	}
	if err := st.style(sh, "B1", "B1", cellStyle{wrap: true, vertical: "top"}); err != nil {
		return err
	}
	row := 2
	for _, s := range guideSteps(phases) {
		if err := st.put(sh, ref(1, row), s.label, cellStyle{bold: s.bold, color: "000000", vertical: "top"}); err != nil {
			return err
		}
		if err := st.put(sh, ref(2, row), s.text, cellStyle{wrap: true, vertical: "top"}); err != nil {
			return err
		}
		row++
	}
	row++ // a blank line
	if err := st.put(sh, ref(1, row), "Example row (format reference)", cellStyle{bold: true, color: "212529", vertical: "top"}); err != nil {
		return err
	}
	if err := st.style(sh, ref(2, row), ref(2, row), cellStyle{wrap: true, vertical: "top"}); err != nil {
		return err
	}
	row++
	// The example's rows from Start on, and the row after, are the team
	// sheet's height
	var tall []int
	for i, e := range guideExample(phases) {
		if err := st.put(sh, ref(1, row), e[0], cellStyle{color: "595959", vertical: "bottom"}); err != nil {
			return err
		}
		if err := st.put(sh, ref(2, row), e[1], cellStyle{italic: true, align: "left", vertical: "bottom"}); err != nil {
			return err
		}
		if i >= 4 {
			tall = append(tall, row)
		}
		row++
	}
	tall = append(tall, row)
	return setHeights(f, sh, 15.75, tall...)
}

// ---- Member tabs -------------------------------------------------------------

func writeMemberTab(f *excelize.File, st *styler, lay teamLayout, sh string, m application.MemberTimeline) error {
	cols := lay.member
	if err := newTab(f, sh); err != nil {
		return err
	}
	widths := []float64{16, 22, 36, 13, 17, 16}
	widths = append(widths, cols.widths([]float64{22, 20, 20, 22, 11, 26}, 20)...)
	widths = append(widths, 18.9, 11, 30)
	if err := setWidths(f, sh, widths); err != nil {
		return err
	}
	if err := st.put(sh, "A1", m.User.ShortName()+" — Ticket Progress Timeline", cellStyle{size: 14, bold: true, color: "1E1E1E", vertical: "bottom"}); err != nil {
		return err
	}

	// Two header rows: the groups, then the columns
	head := func(fill string) cellStyle {
		return cellStyle{bold: true, color: "FFFFFF", fill: fill, align: "center", wrap: true, border: grey}
	}
	for _, g := range []struct {
		from, to int
		name     string
		fill     string
	}{
		{1, cols.phase(0) - 1, "TICKET DETAILS", "1E1E1E"},
		{cols.phase(0), cols.last(), "TIMELINE — HOURS SPENT PER PHASE", "3F4248"},
		{cols.reviews(), cols.totalHours(), "RESULT", "1E1E1E"},
		{cols.remarks(), cols.remarks(), "", "1E1E1E"},
	} {
		if err := st.merge(sh, 2, g.from, g.to, g.name, head(g.fill)); err != nil {
			return err
		}
	}
	names := []string{"Project", "Ticket ID", "Title / Short Description", "Status", "Start Date", "End Date"}
	for _, ph := range lay.phases {
		names = append(names, ph.Label())
	}
	names = append(names, "Review-Back Count (#)", "Total Hours", "Remarks")
	for i, name := range names {
		col := i + 1
		fill := "1E1E1E"
		if col >= cols.phase(0) && col <= cols.last() {
			fill = "3F4248"
		}
		if err := st.put(sh, ref(col, 3), name, head(fill)); err != nil {
			return err
		}
	}
	if err := f.SetRowHeight(sh, 2, 15); err != nil {
		return err
	}
	if err := f.SetRowHeight(sh, 3, 45); err != nil {
		return err
	}
	if err := freeze(f, sh, 3, 3); err != nil {
		return err
	}

	// Every row down to memberReadyRow looks the same, ready to fill in:
	// white boxes, the Total Hours column grey with its formula
	first, last := memberFirstRow, memberReadyRow
	cell := cellStyle{fill: "FFFFFF", border: grey}
	center := cell
	center.align = "center"
	id := center
	id.color = "0000FF"
	date := center
	date.numFmt = "yyyy-mm-dd"
	hours := cell
	hours.numFmt = durationFmt
	count := center
	count.numFmt = "0"
	total := center
	total.bold, total.fill, total.numFmt = true, "ECECEE", durationFmt
	text := cell
	text.wrap = true
	looks := []cellStyle{cell, id, text, center, date, date}
	for range lay.phases {
		looks = append(looks, hours)
	}
	looks = append(looks, count, total, text)
	for c, look := range looks {
		if err := st.style(sh, ref(c+1, first), ref(c+1, last), look); err != nil {
			return err
		}
	}
	for r := first; r <= last; r++ {
		span := cols.span(r)
		formula := fmt.Sprintf(`=IF(COUNT(%s)=0,"",SUM(%s))`, span, span)
		if err := st.set(sh, ref(cols.totalHours(), r), formula); err != nil {
			return err
		}
	}

	// The member's tickets. values[col-1] is column col's.
	for i, t := range m.Tickets {
		r := first + i
		values := make([]any, cols.lastCol())
		values[0] = t.Ticket.Project.String()
		values[1] = ticketNumber(t.Ticket)
		values[2] = t.Title
		values[3] = sheetStatus(t)
		values[4] = excelDate(t.StartDate.String())
		if t.EndDate != nil {
			values[5] = excelDate(t.EndDate.String())
		}
		for i, ph := range lay.phases {
			if h := t.PhaseHours[ph]; h > 0 {
				values[cols.phase(i)-1] = duration(h)
			}
		}
		if t.ReviewBacks > 0 {
			values[cols.reviews()-1] = t.ReviewBacks
		}
		if t.Note != "" {
			values[cols.remarks()-1] = t.Note
		}
		for c, v := range values {
			if err := st.set(sh, ref(c+1, r), v); err != nil {
				return err
			}
		}
		if url := ticketURL(t.Ticket); url != "" {
			linked := id
			linked.underline = true
			if err := st.style(sh, ref(2, r), ref(2, r), linked); err != nil {
				return err
			}
			if err := st.link(sh, ref(2, r), url); err != nil {
				return err
			}
		}
	}

	// Filter buttons, dropdowns and colours, as in the team's sheet
	if err := f.AutoFilter(sh, "A3:"+ref(cols.lastCol(), last), nil); err != nil {
		return err
	}
	// After the filter, which resets it: the team's tab colour
	tab := "FF" + paletteOf(m.User.Team()).header
	if err := f.SetSheetProps(sh, &excelize.SheetPropsOptions{TabColorRGB: &tab}); err != nil {
		return err
	}
	if err := dropdown(f, sh, fmt.Sprintf("D%d:D%d", first, last), sheetStatuses); err != nil {
		return err
	}
	reviews := colName(cols.reviews())
	reviewRange := fmt.Sprintf("%s%d:%s%d", reviews, first, reviews, last)
	// Hours and review-backs: numbers, none below 0
	for _, rng := range []string{cols.colSpan(first, last), reviewRange} {
		dv := excelize.NewDataValidation(true)
		dv.SetSqref(rng)
		if err := dv.SetRange(0, 1e9, excelize.DataValidationTypeDecimal, excelize.DataValidationOperatorGreaterThanOrEqual); err != nil {
			return err
		}
		if err := f.AddDataValidation(sh, dv); err != nil {
			return err
		}
	}
	statusFills := []struct{ status, fill string }{
		{"Done", "C6EFCE"}, {"In Progress", "DDEBF7"}, {"Review Back", "FCE4D6"}, {"For Review", "FFF2CC"}, {"On Hold", "EDEDED"},
	}
	var rules []excelize.ConditionalFormatOptions
	for _, s := range statusFills {
		format, err := f.NewConditionalStyle(&excelize.Style{Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{s.fill}}})
		if err != nil {
			return err
		}
		rules = append(rules, excelize.ConditionalFormatOptions{Type: "cell", Criteria: "==", Value: `"` + s.status + `"`, Format: &format})
	}
	if err := f.SetConditionalFormat(sh, fmt.Sprintf("D%d:D%d", first, last), rules); err != nil {
		return err
	}
	red, err := f.NewConditionalStyle(&excelize.Style{
		Font: &excelize.Font{Color: "9C0006"},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F8CBAD"}},
	})
	if err != nil {
		return err
	}
	return f.SetConditionalFormat(sh, reviewRange, []excelize.ConditionalFormatOptions{
		{Type: "cell", Criteria: ">=", Value: "2", Format: &red},
	})
}
