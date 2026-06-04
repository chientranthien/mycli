package special

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/dbcli/mycli/internal/executor"
)

// ErrExit is returned by the quit handler to signal the REPL to exit.
var ErrExit = errors.New("exit requested")

// CommandHandler is the function signature for special command handlers.
type CommandHandler func(e *executor.SQLExecute, arg string) ([]*executor.QueryResult, error)

// Command describes a single special command.
type Command struct {
	Handler     CommandHandler
	Syntax      string
	Description string
}

// Registry holds all registered special commands.
type Registry struct {
	commands map[string]*Command
	// Ordered names for deterministic help output.
	order []string
}

// NewRegistry creates a registry pre-populated with all built-in commands.
func NewRegistry() *Registry {
	r := &Registry{commands: make(map[string]*Command)}
	r.registerDefaults()
	return r
}

func (r *Registry) register(name string, cmd *Command) {
	if _, exists := r.commands[name]; !exists {
		r.order = append(r.order, name)
	}
	r.commands[name] = cmd
}

// Execute tries to run statement as a special command. Returns (results,
// handled, err). If handled is false the caller should try regular SQL.
func (r *Registry) Execute(e *executor.SQLExecute, statement string) ([]*executor.QueryResult, bool, error) {
	statement = strings.TrimSpace(statement)
	if statement == "" {
		return nil, false, nil
	}

	var name, arg string
	if strings.HasPrefix(statement, `\`) {
		parts := strings.SplitN(statement, " ", 2)
		name = parts[0]
		if len(parts) > 1 {
			arg = strings.TrimSpace(parts[1])
		}
	} else {
		parts := strings.SplitN(statement, " ", 2)
		name = strings.ToLower(parts[0])
		if len(parts) > 1 {
			arg = strings.TrimSpace(parts[1])
		}
	}

	cmd, ok := r.commands[name]
	if !ok {
		return nil, false, nil
	}

	results, err := cmd.Handler(e, arg)
	return results, true, err
}

// Commands returns all registered commands.
func (r *Registry) Commands() map[string]*Command {
	return r.commands
}

// OrderedNames returns command names in registration order.
func (r *Registry) OrderedNames() []string {
	return r.order
}

// ---------------------------------------------------------------------------
// Built-in commands
// ---------------------------------------------------------------------------

func (r *Registry) registerDefaults() {
	r.registerHelp()
	r.registerQuit()
	r.registerUse()
	r.registerStatus()
	r.registerDescribe()
	r.registerListDB()
	r.registerClear()
	r.registerSystem()
	r.registerSource()
	r.registerRehash()
	r.registerNow()
}

func (r *Registry) registerHelp() {
	h := func(_ *executor.SQLExecute, _ string) ([]*executor.QueryResult, error) {
		result := &executor.QueryResult{
			Headers: []string{"Command", "Description"},
		}
		for _, name := range r.order {
			cmd := r.commands[name]
			result.Rows = append(result.Rows, []string{cmd.Syntax, cmd.Description})
		}
		result.Status = fmt.Sprintf("%d rows in set", len(result.Rows))
		return []*executor.QueryResult{result}, nil
	}
	cmd := &Command{Handler: h, Syntax: `\h`, Description: "Show this help."}
	r.register(`\h`, cmd)
	r.register("help", &Command{Handler: h, Syntax: "help", Description: "Show this help."})
	r.register(`\?`, &Command{Handler: h, Syntax: `\?`, Description: "Show this help."})
}

func (r *Registry) registerQuit() {
	h := func(_ *executor.SQLExecute, _ string) ([]*executor.QueryResult, error) {
		return nil, ErrExit
	}
	r.register(`\q`, &Command{Handler: h, Syntax: `\q`, Description: "Quit mycli."})
	r.register("quit", &Command{Handler: h, Syntax: "quit", Description: "Quit mycli."})
	r.register("exit", &Command{Handler: h, Syntax: "exit", Description: "Quit mycli."})
}

func (r *Registry) registerUse() {
	h := func(e *executor.SQLExecute, arg string) ([]*executor.QueryResult, error) {
		if arg == "" {
			return nil, fmt.Errorf("USE requires a database name")
		}
		dbName := strings.TrimRight(strings.Trim(arg, "`\"'"), ";")
		if err := e.ChangeDatabase(dbName); err != nil {
			return nil, err
		}
		result := &executor.QueryResult{
			Status: fmt.Sprintf("You are now connected to database \"%s\"", dbName),
		}
		return []*executor.QueryResult{result}, nil
	}
	r.register(`\u`, &Command{Handler: h, Syntax: `\u dbname`, Description: "Change to a new database."})
	r.register("use", &Command{Handler: h, Syntax: "use dbname", Description: "Change to a new database."})
}

func (r *Registry) registerStatus() {
	h := func(e *executor.SQLExecute, _ string) ([]*executor.QueryResult, error) {
		result := &executor.QueryResult{
			Headers: []string{"Property", "Value"},
			Rows: [][]string{
				{"Host", e.Host()},
				{"Port", fmt.Sprintf("%d", e.Port())},
				{"User", e.User()},
				{"Database", e.Database()},
				{"Server Version", e.ServerVersion()},
				{"Charset", e.CharSet()},
				{"Connection ID", fmt.Sprintf("%d", e.ConnectionID())},
			},
		}
		return []*executor.QueryResult{result}, nil
	}
	r.register(`\s`, &Command{Handler: h, Syntax: `\s`, Description: "Get status information from the server."})
	r.register("status", &Command{Handler: h, Syntax: "status", Description: "Get status information from the server."})
}

func (r *Registry) registerDescribe() {
	h := func(e *executor.SQLExecute, arg string) ([]*executor.QueryResult, error) {
		if arg == "" {
			tables, err := e.Tables()
			if err != nil {
				return nil, err
			}
			result := &executor.QueryResult{
				Headers: []string{"Tables_in_" + e.Database()},
			}
			for _, t := range tables {
				result.Rows = append(result.Rows, []string{t})
			}
			result.Status = fmt.Sprintf("%d rows in set", len(result.Rows))
			return []*executor.QueryResult{result}, nil
		}
		tbl := strings.ReplaceAll(strings.Trim(arg, "`"), "`", "``")
		return e.Run(fmt.Sprintf("DESCRIBE `%s`", tbl))
	}
	r.register(`\dt`, &Command{Handler: h, Syntax: `\dt [table]`, Description: "List or describe tables."})
}

func (r *Registry) registerListDB() {
	h := func(e *executor.SQLExecute, _ string) ([]*executor.QueryResult, error) {
		return e.Run("SHOW DATABASES")
	}
	r.register(`\l`, &Command{Handler: h, Syntax: `\l`, Description: "List databases."})
}

func (r *Registry) registerClear() {
	h := func(_ *executor.SQLExecute, _ string) ([]*executor.QueryResult, error) {
		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.Command("cmd", "/c", "cls")
		} else {
			cmd = exec.Command("clear")
		}
		cmd.Stdout = os.Stdout
		_ = cmd.Run()
		return nil, nil
	}
	r.register(`\c`, &Command{Handler: h, Syntax: `\c`, Description: "Clear the screen."})
}

func (r *Registry) registerSystem() {
	h := func(_ *executor.SQLExecute, arg string) ([]*executor.QueryResult, error) {
		if arg == "" {
			return nil, fmt.Errorf(`\! requires a command`)
		}
		cmd := exec.Command("sh", "-c", arg)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Stdin = os.Stdin
		return nil, cmd.Run()
	}
	r.register(`\!`, &Command{Handler: h, Syntax: `\! command`, Description: "Execute a system shell command."})
}

func (r *Registry) registerSource() {
	h := func(e *executor.SQLExecute, arg string) ([]*executor.QueryResult, error) {
		if arg == "" {
			return nil, fmt.Errorf(`\. requires a filename`)
		}
		data, err := os.ReadFile(strings.TrimSpace(arg))
		if err != nil {
			return nil, fmt.Errorf("failed to read file: %w", err)
		}
		return e.Run(string(data))
	}
	r.register(`\.`, &Command{Handler: h, Syntax: `\. filename`, Description: "Execute commands from a file."})
	r.register("source", &Command{Handler: h, Syntax: "source filename", Description: "Execute commands from a file."})
}

func (r *Registry) registerRehash() {
	h := func(_ *executor.SQLExecute, _ string) ([]*executor.QueryResult, error) {
		result := &executor.QueryResult{Status: "Completions refreshed."}
		return []*executor.QueryResult{result}, nil
	}
	r.register(`\#`, &Command{Handler: h, Syntax: `\#`, Description: "Refresh auto-completions."})
	r.register("rehash", &Command{Handler: h, Syntax: "rehash", Description: "Refresh auto-completions."})
}

func (r *Registry) registerNow() {
	h := func(_ *executor.SQLExecute, _ string) ([]*executor.QueryResult, error) {
		result := &executor.QueryResult{
			Headers: []string{"Current Time"},
			Rows:    [][]string{{time.Now().Format("2006-01-02 15:04:05")}},
			Status:  "1 row in set",
		}
		return []*executor.QueryResult{result}, nil
	}
	r.register(`\now`, &Command{Handler: h, Syntax: `\now`, Description: "Show current date and time."})
}
