package repl

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/c-bata/go-prompt"
)

func TestLoadHistoryEntriesReadsPromptToolkitFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history")
	err := os.WriteFile(
		path,
		[]byte("# 2026-05-11 10:00:00\n+SELECT 1;\n\n# 2026-05-11 10:01:00\n+SELECT\n+  2;\n\n"),
		0o600,
	)
	if err != nil {
		t.Fatal(err)
	}

	got := loadHistoryEntries(path)
	want := []string{"SELECT 1;", "SELECT\n  2;"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestStatementHistoryAddWritesPromptToolkitFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history")
	h := &statementHistory{path: path}

	h.add("SELECT\n  1;")

	got := loadHistoryEntries(path)
	want := []string{"SELECT\n  1;"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestStatementHistoryReverseSearchCyclesMatches(t *testing.T) {
	h := &statementHistory{
		entries: []string{
			"SELECT 1;",
			"SHOW TABLES;",
			"SELECT 2;",
		},
	}

	buf := prompt.NewBuffer()

	h.searchPrevious(buf)
	h.appendSearchRune(buf, 's')
	h.appendSearchRune(buf, 'e')
	h.appendSearchRune(buf, 'l')
	h.appendSearchRune(buf, 'e')
	h.appendSearchRune(buf, 'c')
	h.appendSearchRune(buf, 't')

	if got := buf.Text(); got != "SELECT 2;" {
		t.Fatalf("first search got %q", got)
	}

	h.searchPrevious(buf)
	if got := buf.Text(); got != "SELECT 1;" {
		t.Fatalf("second search got %q", got)
	}
}

func TestStatementHistoryReverseSearchUsesMostRecentForEmptySearch(t *testing.T) {
	h := &statementHistory{
		entries: []string{
			"SELECT 1;",
			"SHOW TABLES;",
		},
	}

	buf := prompt.NewBuffer()
	h.searchPrevious(buf)

	if got := buf.Text(); got != "" {
		t.Fatalf("got %q", got)
	}
	if !h.searchActive {
		t.Fatal("search was not active")
	}
}

func TestStatementHistoryAppendSearchRuneNarrowsSearch(t *testing.T) {
	h := &statementHistory{
		entries: []string{
			"SELECT 1;",
			"SHOW TABLES;",
		},
	}

	buf := prompt.NewBuffer()
	h.searchPrevious(buf)
	h.appendSearchRune(buf, 's')
	h.appendSearchRune(buf, 'e')

	if got := buf.Text(); got != "SELECT 1;" {
		t.Fatalf("got %q", got)
	}
	if h.searchPrefix() != "(reverse-i-search)`se': "+strings.Repeat(" ", historySearchTermWidth-2) {
		t.Fatalf("prefix = %q", h.searchPrefix())
	}
}

func TestStatementHistoryAppendSearchRuneDoesNotAppendToMatchedText(t *testing.T) {
	h := &statementHistory{
		entries: []string{
			"show tables",
		},
	}

	buf := prompt.NewBuffer()
	h.searchPrevious(buf)

	for _, ch := range "showt" {
		h.appendSearchRune(buf, ch)
	}

	if got := buf.Text(); got != "" {
		t.Fatalf("got %q", got)
	}
	if h.searchTerm != "showt" {
		t.Fatalf("searchTerm = %q", h.searchTerm)
	}
}

func TestStatementHistoryStartEmptySearchWaitsForKeyword(t *testing.T) {
	h := &statementHistory{
		entries: []string{
			"SELECT 1;",
			"SHOW TABLES;",
		},
	}

	buf := prompt.NewBuffer()
	buf.InsertText("original", false, true)
	h.startEmptySearch(buf)

	if got := buf.Text(); got != "" {
		t.Fatalf("got %q", got)
	}
	if h.searchPrefix() != "(reverse-i-search)`': "+strings.Repeat(" ", historySearchTermWidth) {
		t.Fatalf("prefix = %q", h.searchPrefix())
	}

	h.appendSearchRune(buf, 's')
	h.appendSearchRune(buf, 'h')

	if got := buf.Text(); got != "SHOW TABLES;" {
		t.Fatalf("got %q", got)
	}
}

func TestStatementHistoryCancelSearchRestoresOriginalText(t *testing.T) {
	h := &statementHistory{
		entries: []string{
			"SELECT 1;",
		},
	}

	buf := prompt.NewBuffer()
	buf.InsertText("original", false, true)
	h.searchPrevious(buf)
	h.cancelSearch(buf)

	if got := buf.Text(); got != "original" {
		t.Fatalf("got %q", got)
	}
}

func TestSetBufferTextReplacesWholeMultilineBuffer(t *testing.T) {
	buf := prompt.NewBuffer()
	buf.InsertText("show tables\nshow tables\nshow tables", false, true)

	setBufferText(buf, "SELECT 1;")

	if got := buf.Text(); got != "SELECT 1;" {
		t.Fatalf("got %q", got)
	}
}
