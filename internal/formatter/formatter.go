package formatter

import (
	"fmt"
	"strings"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"

	"github.com/dbcli/mycli/internal/executor"
)

// Format represents a supported output format.
type Format string

const (
	FormatASCII    Format = "ascii"
	FormatCSV      Format = "csv"
	FormatTSV      Format = "tsv"
	FormatVertical Format = "vertical"
	FormatMarkdown Format = "markdown"
)

// Formatter renders QueryResult objects in the chosen output format.
type Formatter struct {
	Format             Format
	AutoVerticalOutput bool
	MaxWidth           int
}

func New(format string) *Formatter {
	if format == "" {
		format = "ascii"
	}
	return &Formatter{
		Format: Format(format),
	}
}

// FormatOutput renders a single QueryResult as a printable string.
func (f *Formatter) FormatOutput(result *executor.QueryResult) string {
	if result == nil {
		return ""
	}
	if len(result.Headers) == 0 {
		return result.Status
	}

	format := f.Format
	if result.Vertical {
		format = FormatVertical
	}

	switch format {
	case FormatVertical:
		return f.renderVertical(result)
	case FormatCSV:
		return f.renderDelimited(result, ",")
	case FormatTSV:
		return f.renderDelimited(result, "\t")
	case FormatMarkdown:
		return f.renderMarkdown(result)
	default:
		return f.renderTable(result)
	}
}

func (f *Formatter) renderTable(r *executor.QueryResult) string {
	tw := table.NewWriter()

	header := make(table.Row, len(r.Headers))
	for i, h := range r.Headers {
		header[i] = h
	}
	tw.AppendHeader(header)

	for _, row := range r.Rows {
		tr := make(table.Row, len(row))
		for i, v := range row {
			tr[i] = v
		}
		tw.AppendRow(tr)
	}

	tw.SetStyle(table.StyleLight)
	tw.Style().Options.SeparateRows = false
	tw.Style().Format.Header = text.FormatDefault

	var sb strings.Builder
	sb.WriteString(tw.Render())
	if r.Status != "" {
		sb.WriteByte('\n')
		sb.WriteString(r.Status)
	}
	return sb.String()
}

func (f *Formatter) renderVertical(r *executor.QueryResult) string {
	maxLen := 0
	for _, h := range r.Headers {
		if len(h) > maxLen {
			maxLen = len(h)
		}
	}

	var sb strings.Builder
	for i, row := range r.Rows {
		fmt.Fprintf(&sb, "*************************** %d. row ***************************\n", i+1)
		for j, h := range r.Headers {
			val := ""
			if j < len(row) {
				val = row[j]
			}
			fmt.Fprintf(&sb, "%*s: %s\n", maxLen, h, val)
		}
	}
	if r.Status != "" {
		sb.WriteString(r.Status)
	}
	return sb.String()
}

func (f *Formatter) renderDelimited(r *executor.QueryResult, delim string) string {
	var sb strings.Builder
	sb.WriteString(strings.Join(r.Headers, delim))
	sb.WriteByte('\n')
	for _, row := range r.Rows {
		sb.WriteString(strings.Join(row, delim))
		sb.WriteByte('\n')
	}
	if r.Status != "" {
		sb.WriteString(r.Status)
	}
	return sb.String()
}

func (f *Formatter) renderMarkdown(r *executor.QueryResult) string {
	tw := table.NewWriter()

	header := make(table.Row, len(r.Headers))
	for i, h := range r.Headers {
		header[i] = h
	}
	tw.AppendHeader(header)

	for _, row := range r.Rows {
		tr := make(table.Row, len(row))
		for i, v := range row {
			tr[i] = v
		}
		tw.AppendRow(tr)
	}

	var sb strings.Builder
	sb.WriteString(tw.RenderMarkdown())
	if r.Status != "" {
		sb.WriteByte('\n')
		sb.WriteString(r.Status)
	}
	return sb.String()
}
