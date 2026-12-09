// Package output renders structured values to an io.Writer in one of three
// formats: table, json, or yaml.
//
// The Format constants (Table, JSON, YAML) correspond to the values accepted
// by the --format flag defined in the cli package. Render should be called
// with the format value obtained from viper ("format" key) after the root
// command is constructed.
//
// Table rendering is driven by the `table` struct tag. Only fields with a
// non-empty, non-"-" table tag are included. The tag value becomes the column
// header. Fields without a table tag are silently omitted.
//
//	type Item struct {
//	    ID       string `table:"ID,priority=9"   json:"id"`
//	    Name     string `table:"Name,priority=8" json:"name"`
//	    Notes    string `table:"Notes,priority=2" json:"notes"`
//	    internal string  // no tag — not rendered
//	}
//
// The optional priority=N option (0-9, default 5) controls which columns are
// hidden first when total content width exceeds terminal width. Lower priority
// hides first; stable column order (no reordering, only hide). Columns are
// hidden only when their minimum widths (header width, at least 3 cells) do
// not fit; otherwise overlong cells are ellipsized, never wrapped.
//
// The optional bare id option marks an identifier column (UUIDs, keys): its
// cells are never ellipsized and it is dropped only after every other column.
//
//	ID string `table:"ID,priority=9,id"`
//
// Width fitting applies only when the writer is a terminal. Any other writer
// (pipe, file, buffer) gets every column with every cell whole.
//
// Render accepts both a single struct and a slice of structs for table mode.
// For JSON and YAML, v is passed directly to the respective encoder.
//
// Note: an empty slice produces no output at all — not even a header row.
// If callers need to show "no results" messaging, check len before calling Render.
package output

import (
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// Format is the output format specifier. Use the package-level constants
// Table, JSON, and YAML; do not construct arbitrary string values.
type Format = string

const (
	JSON  Format = "json"  // JSON renders v as indented JSON.
	YAML  Format = "yaml"  // YAML renders v as YAML.
	Table Format = "table" // Table renders v using struct `table:""` tags.
	CSV   Format = "csv"   // CSV renders v as comma-separated values.
	Text  Format = "text"  // Text renders v as plain text (kv/lines/paragraph).
	Human Format = "human" // Human renders v via a bespoke per-type renderer.
)

// isTagDriven reports whether format projects values through their
// `table:""` tags into a flat, columnar document.
//
// These formats cannot express a nested {data, _meta} envelope: wrapping
// the payload hands them an untagged struct, from which they resolve zero
// columns and return nil having written nothing. They therefore render
// the payload unwrapped and receive provenance as a trailing stderr
// footer instead.
//
// human belongs here despite dispatching to [HumanRenderer] first: its
// fallback is the table renderer, and the wrapper would not satisfy
// HumanRenderer either, so it degrades identically.
func isTagDriven(format Format) bool {
	switch format {
	case Table, CSV, Text, Human:
		return true
	default:
		return false
	}
}

// defaultPriority is assigned to columns whose tag omits priority=N.
const defaultPriority = 5

// fallbackWidth is the width used when w is a terminal whose size cannot be
// read. Wide enough to fit most realistic tables without forcing column hides.
const fallbackWidth = 200

// unboundedWidth is the width budget for output that is not a terminal
// (pipes, files, tests): no column is dropped and no cell is clipped, the
// ls/gh/kubectl convention. Consumers of piped output (grep, awk, e2e
// assertions) need whole cells; clipping is a display aid for humans.
const unboundedWidth = 0

// columnSeparator is the inter-column padding used by the tabwriter and by
// width estimation. tabwriter.NewWriter passes 2 as padding below.
const columnSeparator = 2

// RegisterFlags adds the standard output persistent flags to cmd and binds
// them to keys in v. Equivalent to RegisterFlagsWith(cmd, v) with no
// options. The default --format value is "table".
//
// Registered flags: --format, --format-opt, --format-help, --cols (alias
// --columns), --template, --output (-o).
func RegisterFlags(cmd *cobra.Command, v *viper.Viper) {
	RegisterFlagsWith(cmd, v)
}

// stderrWriter is the destination for trailing provenance footers in
// Table mode. Tests redirect it; production code writes to os.Stderr.
var stderrWriter io.Writer = os.Stderr

// Render writes v to w in the requested format.
//
// Render is a thin compatibility shim over the Default registry. Resolution
// order: registry lookup by format key. Existing callers passing "json",
// "yaml", or "table" see no behavior change.
//
// Optional RenderOptions configure per-call behavior. WithProvenance(m)
// attaches a Metadata envelope: JSON/YAML wrap the payload in
// {"data": <v>, "_meta": <m>}; the tag-driven formats (table, csv, text,
// human) render v unchanged and print a single trailing stderr footer
// line instead, because a flat columnar projection has nowhere to nest
// an envelope.
//
// Render supplies each formatter's declared option defaults (see
// [Formatter.Options]) exactly as Dispatch does. WithCols(names) projects
// to the named columns, validated up front against v's `table:""` tags —
// an unknown name returns an error rather than silently resolving zero
// columns. Callers who need to override a formatter option beyond its
// declared default should call Default.Lookup(format) and invoke
// Formatter.Render directly with Options.
func Render(w io.Writer, format Format, v any, opts ...RenderOption) error {
	w = Rendered(w)
	f, ok := Default.Lookup(format)
	if !ok {
		return fmt.Errorf("unknown output format %q (valid: %s)",
			format, strings.Join(Default.Keys(), ", "))
	}

	cfg := renderConfig{}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.tableStyle == nil {
		cfg.tableStyle = getDefaultTableStyle()
	}

	// WithCols is documented to error on an unknown column name. Dispatch
	// enforces this via validateCols before calling Formatter.Render
	// directly; Render must apply the same check for callers who invoke it
	// without going through Dispatch, or an unknown name silently resolves
	// zero columns downstream instead of erroring.
	if len(cfg.selectedCols) > 0 {
		if err := validateCols(v, cfg.selectedCols); err != nil {
			return err
		}
	}

	// Materialize the formatter's declared option defaults. Passing a nil
	// Options map here silently defeats every default declared in an
	// OptionSpec — csv's delimiter (",") among them, which made every
	// Render(w, CSV, v) call fail the one-character check. ParseOptions
	// with no user pairs yields exactly the declared defaults.
	formatOpts, err := ParseOptions(nil, f.Options())
	if err != nil {
		return fmt.Errorf("output format %q: %w", format, err)
	}

	// Only the structured formats can carry provenance inline; the
	// tag-driven ones derive their columns from `table:""` tags and would
	// resolve zero columns on the untagged wrapper struct, emitting
	// nothing at all while still returning nil.
	payload := v
	selectedCols := cfg.selectedCols
	if cfg.provenance != nil && !isTagDriven(format) {
		// Project the payload down to the selected columns BEFORE
		// wrapping it in the envelope, not after: the envelope struct
		// carries no `table:""` tags of its own, so handing it (rather
		// than the value underneath it) to the formatter's own cols
		// projection resolves zero columns and collapses "data"/"_meta"
		// down to "{}". Pre-projecting here keeps the envelope intact and
		// lets the formatter's own cols handling stay a no-op below.
		data := v
		if len(selectedCols) > 0 {
			projected, err := projectToOrdered(v, selectedCols)
			if err != nil {
				return err
			}
			data = projected
			selectedCols = nil
		}
		payload = struct {
			Data any       `json:"data"  yaml:"data"`
			Meta *Metadata `json:"_meta" yaml:"_meta"`
		}{Data: data, Meta: cfg.provenance}
	}

	// Styled table path: when the caller supplied WithTableStyle and the
	// writer is a TTY, route through the lipgloss-backed renderer instead
	// of the registered tabwriter formatter. Non-TTY writers (pipes,
	// files, tests) always fall through to the plain renderer so command
	// output stays diff-friendly and ANSI-free.
	if format == Table && cfg.tableStyle != nil && writerIsTTY(w) {
		if err := renderStyledTable(w, payload, selectedCols, *cfg.tableStyle, cfg.rowEmphasis); err != nil {
			return err
		}
	} else {
		if err := f.Render(w, payload, formatOpts, selectedCols); err != nil {
			return err
		}
	}

	if cfg.provenance != nil && isTagDriven(format) {
		fmt.Fprintf(stderrWriter, "Source: %s (fetched %s, method=%s)\n",
			cfg.provenance.Source,
			cfg.provenance.FetchedAt.Format(time.RFC3339),
			cfg.provenance.Method,
		)
	}
	return nil
}

// renderTable writes v as an aligned table. When v is a slice, all elements
// must be the same concrete struct type; column headers are derived once from
// the first element's `table` tags and reused for every row.
//
// selected, when non-empty, restricts output to columns whose tag header
// matches one of the names AND emits them in selected order — --cols
// reorders as well as selects. With selected empty, column order falls back
// to struct field order. An unknown name in selected returns an error.
func renderTable(w io.Writer, v any, selected []string) error {
	return renderTableAt(w, v, selected, outputWidth(w))
}

// renderTableAt is renderTable with an explicit width budget. A width <= 0
// (unboundedWidth) disables column dropping and cell truncation.
func renderTableAt(w io.Writer, v any, selected []string, width int) error {
	rv := reflect.ValueOf(v)

	var elemType reflect.Type
	var elems []reflect.Value
	if rv.Kind() == reflect.Slice {
		if rv.Len() == 0 {
			return nil
		}
		elemType = rv.Index(0).Type()
		elems = make([]reflect.Value, rv.Len())
		for i := range rv.Len() {
			e := rv.Index(i)
			if e.Kind() == reflect.Pointer {
				e = e.Elem()
			}
			elems[i] = e
		}
	} else {
		elemType = rv.Type()
		elems = []reflect.Value{rv}
	}

	cols := tableColumns(elemType)
	if len(cols) == 0 {
		// A type with no `table:""` tags renders as zero bytes with a nil
		// error. This is a silent failure, not a contract: see
		// docs/adopters/reference/output.md, which states emptiness is
		// decided by row count, "never column count". Callers must not
		// rely on it — hand the tag-driven formats a tagged row type (see
		// the StatusRow projection in go/console/cli/status.go) rather
		// than an untagged wrapper. Promoting this to an error is a
		// breaking change across every adopter and several in-tree call
		// sites still depend on the silence, so it needs its own change.
		return nil
	}
	if len(selected) > 0 {
		filtered, err := filterColumns(cols, selected)
		if err != nil {
			return err
		}
		// Re-number colIdx so it indexes the post-filter row layout used
		// by the renderers below. filterColumns emits in the user's
		// --cols order but does not renumber, so we do it here.
		for i := range filtered {
			filtered[i].colIdx = i
		}
		cols = filtered
	}

	rows := make([][]string, len(elems))
	for i, e := range elems {
		row := make([]string, len(cols))
		for j, c := range cols {
			row[j] = linkifyCell(fmt.Sprintf("%v", e.Field(c.fieldIdx)))
		}
		rows[i] = row
	}

	visible := selectVisibleColumns(cols, rows, width)
	// Absorb any residual overflow by clipping cell contents (identifier
	// columns excepted). Dropping columns alone cannot fit a table whose
	// single widest cell already exceeds the budget, and deleting data to
	// hide that is worse than showing it elided.
	rows = fitCellsToWidth(visible, rows, width)

	tw := tabwriter.NewWriter(w, 0, 0, columnSeparator, ' ', 0)
	defer tw.Flush()

	headers := make([]string, len(visible))
	for i, c := range visible {
		headers[i] = c.header
	}
	fmt.Fprintln(tw, strings.Join(headers, "\t"))

	for _, row := range rows {
		out := make([]string, len(visible))
		for i, c := range visible {
			out[i] = row[c.colIdx]
		}
		fmt.Fprintln(tw, strings.Join(out, "\t"))
	}
	return nil
}

// column describes one rendered column derived from a struct field.
type column struct {
	header   string
	fieldIdx int
	colIdx   int // index into the full row before any hiding
	priority int
	ident    bool // identifier column: never ellipsized (tag option "id")
}

// tableColumns returns the columns derived from the `table` tag on each
// exported field. Tag form: "Header", optionally followed by comma-separated
// options priority=N (N=0-9) and id (identifier column, never ellipsized).
// Fields without a tag, or with tag value "-", are excluded.
func tableColumns(t reflect.Type) []column {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	var cols []column
	for i := range t.NumField() {
		tag := t.Field(i).Tag.Get("table")
		if tag == "" || tag == "-" {
			continue
		}
		header, prio, ident := parseTableTagOpts(tag)
		cols = append(cols, column{
			header:   header,
			fieldIdx: i,
			colIdx:   len(cols),
			priority: prio,
			ident:    ident,
		})
	}
	return cols
}

// parseTableTag splits "Header,priority=N" into (Header, N). Missing or
// malformed priority defaults to defaultPriority. Out-of-range values are
// clamped to [0, 9].
func parseTableTag(tag string) (header string, priority int) {
	header, priority, _ = parseTableTagOpts(tag)
	return header, priority
}

// parseTableTagOpts is parseTableTag plus the bare "id" option, which marks
// the column as an identifier: its cells are never ellipsized.
func parseTableTagOpts(tag string) (header string, priority int, ident bool) {
	priority = defaultPriority
	parts := strings.Split(tag, ",")
	header = strings.TrimSpace(parts[0])
	for _, opt := range parts[1:] {
		opt = strings.TrimSpace(opt)
		if opt == "id" {
			ident = true
			continue
		}
		const prefix = "priority="
		if !strings.HasPrefix(opt, prefix) {
			continue
		}
		n, err := strconv.Atoi(opt[len(prefix):])
		if err != nil {
			continue
		}
		if n < 0 {
			n = 0
		} else if n > 9 {
			n = 9
		}
		priority = n
	}
	return header, priority, ident
}

// selectVisibleColumns drops the lowest-priority columns only while the
// remaining columns' minimum widths (see columnMinWidths) still overflow
// ttyWidth. Identifier columns are dropped last. Once the minimums fit, the remaining overflow is the job of
// fitCellsToWidth, which ellipsizes the widest cells; deleting a column for
// an overlong cell would hide data that truncation can keep. Column order
// is preserved (only hides; never reorders).
//
// Ties on priority drop rightmost-first. If a single column remains and
// still does not fit, it is kept and clipped.
func selectVisibleColumns(cols []column, rows [][]string, ttyWidth int) []column {
	if ttyWidth <= 0 {
		return cols
	}
	if fitsWidth(cols, rows, ttyWidth) {
		return cols
	}
	return dropUntilMinimaFit(cols, rows, ttyWidth, tabSeparators)
}

// tabSeparators is the layout overhead of the tabwriter renderer for n
// columns: columnSeparator between each pair.
func tabSeparators(n int) int { return columnSeparator * max(n-1, 0) }

// dropUntilMinimaFit drops lowest-priority columns until the columns'
// minimum widths plus overhead(n) fit ttyWidth. overhead is the width the
// renderer spends on separators and borders for n columns.
func dropUntilMinimaFit(cols []column, rows [][]string, ttyWidth int, overhead func(n int) int) []column {
	visible := append([]column(nil), cols...)
	mins := make(map[int]int, len(cols))
	for i, m := range columnMinWidths(cols, rows) {
		mins[cols[i].colIdx] = m
	}
	for len(visible) > 1 && minContentWidth(visible, mins)+overhead(len(visible)) > ttyWidth {
		visible = dropColumnAt(visible, lowestPriorityIndex(visible))
	}
	return visible
}

// dropColumnAt returns a copy of visible without the column at idx, leaving
// the input untouched.
func dropColumnAt(visible []column, idx int) []column {
	out := make([]column, 0, len(visible)-1)
	out = append(out, visible[:idx]...)
	out = append(out, visible[idx+1:]...)
	return out
}

// lowestPriorityIndex returns the index of the column to drop next: the
// lowest-priority column, identifier columns only once no other column
// remains. Ties broken by rightmost-first (higher index wins among ties).
func lowestPriorityIndex(visible []column) int {
	idx := 0
	for i := 1; i < len(visible); i++ {
		if visible[i].ident != visible[idx].ident {
			if visible[idx].ident {
				idx = i
			}
			continue
		}
		if visible[i].priority < visible[idx].priority {
			idx = i
			continue
		}
		if visible[i].priority == visible[idx].priority && i > idx {
			idx = i
		}
	}
	return idx
}

// fitsWidth reports whether the given columns fit within ttyWidth.
func fitsWidth(cols []column, rows [][]string, ttyWidth int) bool {
	return tableWidth(cols, rows) <= ttyWidth
}

// tableWidth is the sum of per-column max widths plus separator padding.
// Widths are measured in terminal cells, not bytes: a multibyte or East
// Asian wide rune would otherwise be counted as several columns' worth of
// space it does not occupy.
func tableWidth(cols []column, rows [][]string) int {
	if len(cols) == 0 {
		return 0
	}
	total := columnSeparator * (len(cols) - 1)
	for _, w := range columnWidths(cols, rows) {
		total += w
	}
	return total
}

// outputWidth returns the width budget for w: the terminal width when w is
// a terminal (fallbackWidth if the size cannot be read), unboundedWidth
// otherwise. The decision keys on w itself, the same test the styled path
// uses (writerIsTTY), not on the process's stdout.
func outputWidth(w io.Writer) int {
	f, ok := w.(*os.File)
	if !ok || !writerIsTTY(w) {
		return unboundedWidth
	}
	n, _, err := term.GetSize(f.Fd())
	if err != nil || n <= 0 {
		return fallbackWidth
	}
	return n
}
