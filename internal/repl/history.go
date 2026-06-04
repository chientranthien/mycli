package repl

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/c-bata/go-prompt"
)

type statementHistory struct {
	path         string
	entries      []string
	searchActive bool
	searchTerm   string
	searchIndex  int
	lastMatch    string
	originalText string
}

const historySearchTermWidth = 32

func newStatementHistory(path string) *statementHistory {
	if envPath := os.Getenv("MYCLI_HISTFILE"); envPath != "" {
		path = envPath
	}

	h := &statementHistory{path: expandPath(path)}
	h.entries = loadHistoryEntries(h.path)
	h.searchIndex = len(h.entries)
	return h
}

func (h *statementHistory) add(statement string) {
	statement = strings.TrimSpace(statement)
	if statement == "" {
		return
	}
	if len(h.entries) > 0 && h.entries[len(h.entries)-1] == statement {
		h.resetSearch()
		return
	}

	h.entries = append(h.entries, statement)
	h.resetSearch()
	_ = appendHistoryEntry(h.path, statement)
}

func (h *statementHistory) searchPrevious(buf *prompt.Buffer) {
	if !h.searchActive {
		h.startEmptySearch(buf)
		return
	}
	if h.searchTerm == "" {
		return
	}
	if match, ok := h.reverseSearch(); ok {
		setBufferText(buf, match)
	}
}

func (h *statementHistory) startEmptySearch(buf *prompt.Buffer) {
	if h.searchActive {
		return
	}
	h.searchActive = true
	h.searchTerm = ""
	h.searchIndex = len(h.entries)
	h.lastMatch = ""
	h.originalText = buf.Text()
	setBufferText(buf, "")
}

func (h *statementHistory) appendSearchRune(buf *prompt.Buffer, r rune) {
	if !h.searchActive {
		h.startSearch(buf.Text())
	}
	h.searchTerm += string(r)
	h.searchIndex = len(h.entries)
	if match, ok := h.reverseSearch(); ok {
		setBufferText(buf, match)
		return
	}
	setBufferText(buf, "")
}

func (h *statementHistory) backspaceSearch(buf *prompt.Buffer) {
	if !h.searchActive {
		return
	}

	runes := []rune(h.searchTerm)
	if len(runes) == 0 {
		h.cancelSearch(buf)
		return
	}

	h.searchTerm = string(runes[:len(runes)-1])
	h.searchIndex = len(h.entries)
	if match, ok := h.reverseSearch(); ok {
		setBufferText(buf, match)
		return
	}
	setBufferText(buf, h.originalText)
}

func (h *statementHistory) cancelSearch(buf *prompt.Buffer) {
	if !h.searchActive {
		return
	}
	original := h.originalText
	h.resetSearch()
	setBufferText(buf, original)
}

func (h *statementHistory) acceptSearch() {
	if !h.searchActive {
		return
	}
	h.searchActive = false
	h.searchTerm = ""
	h.searchIndex = len(h.entries)
	h.lastMatch = ""
	h.originalText = ""
}

func (h *statementHistory) searchPrefix() string {
	term := h.searchTerm
	if len([]rune(term)) > historySearchTermWidth {
		runes := []rune(term)
		term = string(runes[:historySearchTermWidth])
	}
	padding := strings.Repeat(" ", historySearchTermWidth-len([]rune(term)))
	if h.lastMatch == "" && h.searchTerm != "" {
		return "(failed reverse-i-search)`" + term + "': " + padding
	}
	return "(reverse-i-search)`" + term + "': " + padding
}

func (h *statementHistory) startSearch(current string) {
	h.searchActive = true
	h.searchTerm = current
	h.searchIndex = len(h.entries)
	h.lastMatch = ""
	h.originalText = current
}

func (h *statementHistory) reverseSearch() (string, bool) {
	if len(h.entries) == 0 {
		return "", false
	}

	term := strings.ToLower(h.searchTerm)
	for i := h.searchIndex - 1; i >= 0; i-- {
		if term == "" || strings.Contains(strings.ToLower(h.entries[i]), term) {
			h.searchIndex = i
			h.lastMatch = h.entries[i]
			return h.lastMatch, true
		}
	}
	for i := len(h.entries) - 1; i > h.searchIndex; i-- {
		if term == "" || strings.Contains(strings.ToLower(h.entries[i]), term) {
			h.searchIndex = i
			h.lastMatch = h.entries[i]
			return h.lastMatch, true
		}
	}

	return "", false
}

func (h *statementHistory) resetSearch() {
	h.searchActive = false
	h.searchTerm = ""
	h.searchIndex = len(h.entries)
	h.lastMatch = ""
	h.originalText = ""
}

func loadHistoryEntries(path string) []string {
	if path == "" {
		return nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	var entries []string
	var lines []string

	addPromptToolkitEntry := func() {
		if len(lines) == 0 {
			return
		}
		entry := strings.TrimSuffix(strings.Join(lines, ""), "\n")
		entry = strings.TrimSuffix(entry, "\r")
		if strings.TrimSpace(entry) != "" {
			entries = append(entries, entry)
		}
		lines = nil
	}

	for _, line := range strings.SplitAfter(string(data), "\n") {
		switch {
		case strings.HasPrefix(line, "#"):
			addPromptToolkitEntry()
		case strings.HasPrefix(line, "+"):
			lines = append(lines, strings.TrimPrefix(line, "+"))
		case strings.TrimSpace(line) == "":
			addPromptToolkitEntry()
		default:
			addPromptToolkitEntry()
			entry := strings.TrimRight(line, "\r\n")
			if strings.TrimSpace(entry) != "" {
				entries = append(entries, entry)
			}
		}
	}
	addPromptToolkitEntry()

	return entries
}

func appendHistoryEntry(path string, statement string) error {
	if path == "" {
		return nil
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()

	if _, err := fmt.Fprintf(f, "# %s\n", time.Now().Format(time.RFC3339)); err != nil {
		return err
	}
	for _, line := range strings.Split(statement, "\n") {
		if _, err := fmt.Fprintf(f, "+%s\n", line); err != nil {
			return err
		}
	}
	_, err = f.WriteString("\n")
	return err
}

func expandPath(path string) string {
	if path == "" || path == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
		return path
	}
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func setBufferText(buf *prompt.Buffer, text string) {
	buf.DeleteBeforeCursor(len([]rune(buf.Document().TextBeforeCursor())))
	buf.Delete(len([]rune(buf.Document().TextAfterCursor())))
	buf.InsertText(text, false, true)
}
