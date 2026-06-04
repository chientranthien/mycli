package repl

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/c-bata/go-prompt"
	"golang.org/x/term"

	"github.com/dbcli/mycli/internal/completer"
	"github.com/dbcli/mycli/internal/constants"
	"github.com/dbcli/mycli/internal/executor"
	"github.com/dbcli/mycli/internal/formatter"
	"github.com/dbcli/mycli/internal/special"
)

// REPL provides the interactive read-eval-print loop.
type REPL struct {
	exec      *executor.SQLExecute
	comp      *completer.SQLCompleter
	fmtr      *formatter.Formatter
	registry  *special.Registry
	history   *statementHistory
	buffer    []string
	multiline bool
	exit      bool
}

// New creates a configured REPL instance.
func New(
	exec *executor.SQLExecute,
	comp *completer.SQLCompleter,
	fmtr *formatter.Formatter,
	registry *special.Registry,
	historyFile string,
) *REPL {
	return &REPL{
		exec:     exec,
		comp:     comp,
		fmtr:     fmtr,
		registry: registry,
		history:  newStatementHistory(historyFile),
	}
}

// Run starts the interactive prompt loop. It blocks until the user exits.
func (r *REPL) Run() {
	fmt.Printf("mycli %s\n", constants.Version)
	fmt.Printf("MySQL %s\n", r.exec.ServerVersion())
	fmt.Printf("Connected to %s:%d", r.exec.Host(), r.exec.Port())
	if db := r.exec.Database(); db != "" {
		fmt.Printf(", database: %s", db)
	}
	fmt.Println()
	fmt.Println("Type \\h for help.")
	fmt.Println()

	restoreStdin := captureTerminalState()
	defer restoreStdin()

	p := prompt.New(
		r.executorCallback,
		r.comp.Complete,
		prompt.OptionTitle("mycli"),
		prompt.OptionLivePrefix(r.livePrefix),
		prompt.OptionSetExitCheckerOnInput(r.exitChecker),
		prompt.OptionParser(newEscapeSequenceParser(
			prompt.NewStandardInputParser(),
			func() bool { return r.history.searchActive },
			r.history.acceptSearch,
		)),
		prompt.OptionHistory(r.history.entries),
		prompt.OptionAddKeyBind(
			prompt.KeyBind{Key: prompt.ControlLeft, Fn: prompt.GoLeftWord},
			prompt.KeyBind{Key: prompt.ControlRight, Fn: prompt.GoRightWord},
			prompt.KeyBind{Key: prompt.ControlR, Fn: r.searchHistory},
			prompt.KeyBind{Key: prompt.Backspace, Fn: r.searchHistoryBackspace},
			prompt.KeyBind{Key: prompt.ControlH, Fn: r.searchHistoryBackspace},
			prompt.KeyBind{Key: prompt.Escape, Fn: r.cancelHistorySearch},
			prompt.KeyBind{Key: prompt.ControlG, Fn: r.cancelHistorySearch},
		),
		prompt.OptionAddASCIICodeBind(
			r.historySearchASCIIBinds()...,
		),
		prompt.OptionPrefixTextColor(prompt.Cyan),
		prompt.OptionSuggestionBGColor(prompt.DarkGray),
		prompt.OptionSuggestionTextColor(prompt.White),
		prompt.OptionSelectedSuggestionBGColor(prompt.Cyan),
		prompt.OptionSelectedSuggestionTextColor(prompt.Black),
		prompt.OptionDescriptionBGColor(prompt.DarkGray),
		prompt.OptionDescriptionTextColor(prompt.LightGray),
		prompt.OptionSelectedDescriptionBGColor(prompt.Cyan),
		prompt.OptionSelectedDescriptionTextColor(prompt.Black),
		prompt.OptionMaxSuggestion(10),
	)
	p.Run()
}

func captureTerminalState() func() {
	type snapshot struct {
		fd    int
		state *term.State
		file  *os.File
	}

	var snapshots []snapshot
	seen := map[int]bool{}

	addFD := func(fd int, file *os.File) {
		if seen[fd] || !term.IsTerminal(fd) {
			return
		}
		state, err := term.GetState(fd)
		if err != nil {
			return
		}
		seen[fd] = true
		snapshots = append(snapshots, snapshot{fd: fd, state: state, file: file})
	}

	addFD(int(os.Stdin.Fd()), nil)

	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err == nil {
		before := len(snapshots)
		addFD(int(tty.Fd()), tty)
		if len(snapshots) == before {
			_ = tty.Close()
		}
	}

	return func() {
		for _, snap := range snapshots {
			_ = term.Restore(snap.fd, snap.state)
			if snap.file != nil {
				_ = snap.file.Close()
			}
		}
	}
}

func (r *REPL) exitChecker(_ string, breakline bool) bool {
	return breakline && r.exit
}

func (r *REPL) livePrefix() (string, bool) {
	if r.history.searchActive {
		return r.history.searchPrefix(), true
	}
	if r.multiline {
		return "    -> ", true
	}
	db := r.exec.Database()
	if db == "" {
		db = "(none)"
	}
	return db + "> ", true
}

func (r *REPL) executorCallback(input string) {
	r.history.resetSearch()
	trimmed := strings.TrimSpace(input)

	if trimmed == "" {
		if len(r.buffer) > 0 {
			r.multiline = true
		}
		return
	}

	r.buffer = append(r.buffer, input)
	fullInput := strings.TrimSpace(strings.Join(r.buffer, "\n"))

	if r.shouldExecute(fullInput) {
		r.history.add(fullInput)
		r.executeStatement(fullInput)
		r.buffer = nil
		r.multiline = false
	} else {
		r.multiline = true
	}
}

func (r *REPL) searchHistory(buf *prompt.Buffer) {
	r.history.searchPrevious(buf)
}

func (r *REPL) startHistorySearch(buf *prompt.Buffer) {
	r.history.startEmptySearch(buf)
}

func (r *REPL) searchHistoryBackspace(buf *prompt.Buffer) {
	r.history.backspaceSearch(buf)
}

func (r *REPL) cancelHistorySearch(buf *prompt.Buffer) {
	r.history.cancelSearch(buf)
}

func (r *REPL) historySearchASCIIBinds() []prompt.ASCIICodeBind {
	binds := []prompt.ASCIICodeBind{
		{ASCIICode: []byte("\x1b[27;5;82~"), Fn: r.searchHistory},
		{ASCIICode: []byte("\x1b[27;5;114~"), Fn: r.searchHistory},
		{ASCIICode: []byte("\x1b[27;6;82~"), Fn: r.startHistorySearch},
		{ASCIICode: []byte("\x1b[27;6;114~"), Fn: r.startHistorySearch},
		{ASCIICode: []byte("\x1b[82;5u"), Fn: r.searchHistory},
		{ASCIICode: []byte("\x1b[82;6u"), Fn: r.startHistorySearch},
		{ASCIICode: []byte("\x1b[114;5u"), Fn: r.searchHistory},
		{ASCIICode: []byte("\x1b[114;6u"), Fn: r.startHistorySearch},
	}

	for ch := byte(0x20); ch <= 0x7e; ch++ {
		ch := ch
		binds = append(binds, prompt.ASCIICodeBind{
			ASCIICode: []byte{ch},
			Fn: func(buf *prompt.Buffer) {
				if r.history.searchActive {
					r.history.appendSearchRune(buf, rune(ch))
					return
				}
				buf.InsertText(string(ch), false, true)
			},
		})
	}

	return binds
}

func (r *REPL) shouldExecute(s string) bool {
	if strings.HasPrefix(s, `\`) {
		return true
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return false
	}
	first := strings.ToLower(words[0])
	immediateCommands := map[string]bool{
		"quit": true, "exit": true, "help": true,
		"use": true, "status": true, "rehash": true, "source": true,
	}
	if immediateCommands[first] {
		return true
	}
	return strings.HasSuffix(s, ";") ||
		strings.HasSuffix(s, `\G`) ||
		strings.HasSuffix(s, `\g`)
}

func (r *REPL) executeStatement(statement string) {
	results, handled, err := r.registry.Execute(r.exec, statement)
	if err != nil {
		if errors.Is(err, special.ErrExit) {
			fmt.Println("Goodbye!")
			r.exit = true
			return
		}
		fmt.Fprintf(os.Stderr, "Error: %s\n", err)
		return
	}
	if handled {
		if strings.HasPrefix(strings.TrimSpace(statement), `\#`) ||
			strings.ToLower(strings.TrimSpace(statement)) == "rehash" {
			r.comp.RefreshMetadata()
		}
		r.printResults(results)
		return
	}

	results, err = r.exec.Run(statement)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %s\n", err)
		return
	}
	r.printResults(results)
}

func (r *REPL) printResults(results []*executor.QueryResult) {
	for _, result := range results {
		output := r.fmtr.FormatOutput(result)
		if output != "" {
			fmt.Println(output)
		}
	}
}
