package main

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"golang.org/x/term"

	"github.com/dbcli/mycli/internal/completer"
	"github.com/dbcli/mycli/internal/config"
	"github.com/dbcli/mycli/internal/constants"
	"github.com/dbcli/mycli/internal/executor"
	"github.com/dbcli/mycli/internal/formatter"
	"github.com/dbcli/mycli/internal/repl"
	"github.com/dbcli/mycli/internal/special"
)

func main() {
	rootCmd := &cobra.Command{
		Use:           "mycli [database|mysql://user:pass@host:port/database]",
		Short:         "A MySQL CLI with auto-completion and syntax highlighting",
		Long:          "MyCli — A command line client for MySQL with auto-completion and syntax highlighting.",
		RunE:          run,
		Version:       constants.Version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	// Pre-register help without -h shorthand so we can reclaim -h for --host,
	// matching the standard MySQL CLI convention.
	rootCmd.Flags().Bool("help", false, "help for mycli")

	f := rootCmd.Flags()
	f.StringP("host", "h", "", "Host address of the database")
	f.IntP("port", "P", 0, "Port number for connection")
	f.StringP("user", "u", "", "User name to connect to the database")
	f.StringP("password", "p", "", "Password to connect to the database")
	f.Bool("prompt-password", false, "Force password prompt")
	f.StringP("database", "D", "", "Database to use")
	f.StringP("socket", "S", "", "Socket file for connection")
	f.StringP("execute", "e", "", "Execute command and quit")
	f.String("charset", "", "Character set for the connection")
	f.StringP("table-format", "t", "", "Table output format (ascii, csv, tsv, vertical, markdown)")
	f.Bool("warn", true, "Warn before running destructive queries")
	f.String("myclirc", "", "Path to myclirc file")
	f.String("defaults-file", "", "Path to MySQL defaults file")
	f.Bool("auto-vertical-output", false, "Auto switch to vertical output for wide results")
	f.String("ssl-ca", "", "CA file in PEM format")
	f.String("ssl-cert", "", "X509 cert in PEM format")
	f.String("ssl-key", "", "X509 key in PEM format")

	rootCmd.Args = cobra.MaximumNArgs(1)

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run(cmd *cobra.Command, args []string) error {
	f := cmd.Flags()

	myclirc, _ := f.GetString("myclirc")
	cfg, err := config.LoadConfig(myclirc)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to load config: %v\n", err)
		cfg = config.DefaultConfig()
	}

	conn, err := resolveConnectionOptions(f, args)
	if err != nil {
		return err
	}

	password, _ := f.GetString("password")
	promptPwd, _ := f.GetBool("prompt-password")
	if promptPwd || (f.Changed("password") && password == "") {
		fmt.Print("Password: ")
		bytePwd, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if err != nil {
			return fmt.Errorf("failed to read password: %w", err)
		}
		conn.password = string(bytePwd)
	}

	sslCA, _ := f.GetString("ssl-ca")
	sslCert, _ := f.GetString("ssl-cert")
	sslKey, _ := f.GetString("ssl-key")

	var opts []executor.Option
	opts = append(opts, executor.WithCharset(conn.charset))
	if conn.socket != "" {
		opts = append(opts, executor.WithSocket(conn.socket))
	}
	if sslCA != "" || sslCert != "" || sslKey != "" {
		opts = append(opts, executor.WithSSL(sslCA, sslCert, sslKey))
	}

	exec := executor.New(conn.host, conn.port, conn.user, conn.password, conn.database, opts...)
	if err := exec.Connect(); err != nil {
		return fmt.Errorf("connection failed: %w", err)
	}
	defer exec.Close()

	execute, _ := f.GetString("execute")
	if execute != "" {
		return runExecute(exec, execute, cfg, f)
	}

	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return runBatch(exec, cfg, f)
	}

	return runInteractive(exec, cfg, f)
}

func runExecute(exec *executor.SQLExecute, statement string, cfg *config.Config, f interface{ GetString(string) (string, error) }) error {
	tableFormat := resolveTableFormat(f, cfg)
	fmtr := formatter.New(tableFormat)

	results, err := exec.Run(statement)
	if err != nil {
		return err
	}
	for _, r := range results {
		output := fmtr.FormatOutput(r)
		if output != "" {
			fmt.Println(output)
		}
	}
	return nil
}

func runBatch(exec *executor.SQLExecute, cfg *config.Config, f interface{ GetString(string) (string, error) }) error {
	tableFormat := resolveTableFormat(f, cfg)
	fmtr := formatter.New(tableFormat)

	data, err := os.ReadFile("/dev/stdin")
	if err != nil {
		return fmt.Errorf("failed to read stdin: %w", err)
	}

	statements := strings.Split(string(data), ";")
	for _, stmt := range statements {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		results, err := exec.Run(stmt + ";")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %s\n", err)
			continue
		}
		for _, r := range results {
			output := fmtr.FormatOutput(r)
			if output != "" {
				fmt.Println(output)
			}
		}
	}
	return nil
}

func runInteractive(exec *executor.SQLExecute, cfg *config.Config, f interface{ GetString(string) (string, error) }) error {
	tableFormat := resolveTableFormat(f, cfg)

	sp := special.NewRegistry()
	comp := completer.New(exec, sp, cfg.Main.SmartCompletion)
	fmtr := formatter.New(tableFormat)

	comp.RefreshMetadata()

	r := repl.New(exec, comp, fmtr, sp, cfg.Main.HistoryFile)
	r.Run()
	return nil
}

type connectionOptions struct {
	host     string
	port     int
	user     string
	password string
	database string
	socket   string
	charset  string
}

func resolveConnectionOptions(f *pflag.FlagSet, args []string) (connectionOptions, error) {
	conn := connectionOptions{
		host:    constants.DefaultHost,
		port:    constants.DefaultPort,
		user:    constants.DefaultUser,
		charset: constants.DefaultCharset,
	}

	if len(args) > 0 {
		if isMySQLURI(args[0]) {
			parsed, err := parseMySQLURI(args[0])
			if err != nil {
				return conn, err
			}
			conn = parsed.withDefaults(conn)
		} else {
			conn.database = args[0]
		}
	}

	if f.Changed("host") {
		conn.host, _ = f.GetString("host")
	}
	if f.Changed("port") {
		conn.port, _ = f.GetInt("port")
	}
	if f.Changed("user") {
		conn.user, _ = f.GetString("user")
	}
	if f.Changed("password") {
		conn.password, _ = f.GetString("password")
	}
	if f.Changed("database") {
		conn.database, _ = f.GetString("database")
	}
	if f.Changed("socket") {
		conn.socket, _ = f.GetString("socket")
	}
	if f.Changed("charset") {
		conn.charset, _ = f.GetString("charset")
	}

	return conn, nil
}

func isMySQLURI(s string) bool {
	return strings.HasPrefix(strings.ToLower(s), "mysql://")
}

func parseMySQLURI(rawURI string) (connectionOptions, error) {
	u, err := url.Parse(rawURI)
	if err != nil {
		return connectionOptions{}, fmt.Errorf("invalid MySQL URI: %w", err)
	}
	if strings.ToLower(u.Scheme) != "mysql" {
		return connectionOptions{}, fmt.Errorf("unsupported URI scheme %q", u.Scheme)
	}

	conn := connectionOptions{
		host:     u.Hostname(),
		user:     u.User.Username(),
		database: strings.TrimPrefix(u.EscapedPath(), "/"),
	}

	if conn.database != "" {
		db, err := url.PathUnescape(conn.database)
		if err != nil {
			return connectionOptions{}, fmt.Errorf("invalid database in MySQL URI: %w", err)
		}
		conn.database = db
	}

	if password, ok := u.User.Password(); ok {
		conn.password = password
	}

	if rawPort := u.Port(); rawPort != "" {
		port, err := strconv.Atoi(rawPort)
		if err != nil {
			return connectionOptions{}, fmt.Errorf("invalid port in MySQL URI: %q", rawPort)
		}
		conn.port = port
	}

	q := u.Query()
	conn.charset = q.Get("charset")
	conn.socket = q.Get("socket")

	return conn, nil
}

func (c connectionOptions) withDefaults(defaults connectionOptions) connectionOptions {
	if c.host == "" {
		c.host = defaults.host
	}
	if c.port == 0 {
		c.port = defaults.port
	}
	if c.user == "" {
		c.user = defaults.user
	}
	if c.charset == "" {
		c.charset = defaults.charset
	}
	return c
}

func resolveTableFormat(f interface{ GetString(string) (string, error) }, cfg *config.Config) string {
	if tf, _ := f.GetString("table-format"); tf != "" {
		return tf
	}
	if cfg.Main.TableFormat != "" {
		return cfg.Main.TableFormat
	}
	return "ascii"
}
