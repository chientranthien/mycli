package executor

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

// QueryResult holds the output of a single SQL statement execution.
type QueryResult struct {
	Title    string
	Headers  []string
	Rows     [][]string
	Status   string
	Duration time.Duration
	Vertical bool
}

// SQLExecute manages a MySQL connection and runs queries.
type SQLExecute struct {
	db         *sql.DB
	host       string
	port       int
	user       string
	password   string
	database   string
	charset    string
	socket     string
	sslCA      string
	sslCert    string
	sslKey     string
	serverInfo string
	connID     int64
}

type Option func(*SQLExecute)

func WithCharset(charset string) Option {
	return func(e *SQLExecute) { e.charset = charset }
}

func WithSocket(socket string) Option {
	return func(e *SQLExecute) { e.socket = socket }
}

func WithSSL(ca, cert, key string) Option {
	return func(e *SQLExecute) {
		e.sslCA = ca
		e.sslCert = cert
		e.sslKey = key
	}
}

func New(host string, port int, user, password, database string, opts ...Option) *SQLExecute {
	e := &SQLExecute{
		host:     host,
		port:     port,
		user:     user,
		password: password,
		database: database,
		charset:  "utf8mb4",
	}
	for _, opt := range opts {
		opt(e)
	}
	return e
}

// Connect opens the MySQL connection and fetches server metadata.
func (e *SQLExecute) Connect() error {
	dsn := e.buildDSN()
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return fmt.Errorf("failed to open connection: %w", err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return fmt.Errorf("failed to connect: %w", err)
	}
	e.db = db

	row := db.QueryRow("SELECT VERSION(), CONNECTION_ID()")
	_ = row.Scan(&e.serverInfo, &e.connID)

	return nil
}

func (e *SQLExecute) buildDSN() string {
	var b strings.Builder
	b.WriteString(e.user)
	b.WriteByte(':')
	b.WriteString(e.password)
	b.WriteByte('@')

	if e.socket != "" {
		fmt.Fprintf(&b, "unix(%s)", e.socket)
	} else {
		fmt.Fprintf(&b, "tcp(%s:%d)", e.host, e.port)
	}

	b.WriteByte('/')
	b.WriteString(e.database)
	fmt.Fprintf(&b, "?charset=%s&parseTime=true&interpolateParams=true", e.charset)

	// SSL registration is handled separately via mysql.RegisterTLSConfig
	// when the ssl-* flags are provided. Omitted here for brevity.

	return b.String()
}

// Run executes a SQL statement and returns structured results.
func (e *SQLExecute) Run(statement string) ([]*QueryResult, error) {
	if e.db == nil {
		return nil, fmt.Errorf("not connected")
	}

	statement = strings.TrimSpace(statement)
	if statement == "" {
		return nil, nil
	}

	vertical := false
	if strings.HasSuffix(statement, `\G`) {
		statement = strings.TrimSuffix(statement, `\G`)
		vertical = true
	} else if strings.HasSuffix(statement, `\g`) {
		statement = strings.TrimSuffix(statement, `\g`)
	}
	statement = strings.TrimRight(statement, ";")
	statement = strings.TrimSpace(statement)
	if statement == "" {
		return nil, nil
	}

	if isQueryStatement(statement) {
		return e.runQuery(statement, vertical)
	}
	return e.runExec(statement)
}

func isQueryStatement(s string) bool {
	upper := strings.ToUpper(s)
	prefixes := []string{
		"SELECT", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "HELP",
		"CHECK", "ANALYZE", "CHECKSUM", "OPTIMIZE", "REPAIR",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(upper, p) {
			return true
		}
	}
	return false
}

func (e *SQLExecute) runQuery(statement string, vertical bool) ([]*QueryResult, error) {
	start := time.Now()
	rows, err := e.db.Query(statement)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	result := &QueryResult{
		Headers:  columns,
		Vertical: vertical,
	}

	valuePtrs := make([]interface{}, len(columns))
	values := make([]interface{}, len(columns))
	for i := range values {
		valuePtrs[i] = &values[i]
	}

	for rows.Next() {
		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, err
		}
		row := make([]string, len(columns))
		for i, v := range values {
			row[i] = formatValue(v)
		}
		result.Rows = append(result.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	duration := time.Since(start)
	result.Duration = duration
	n := len(result.Rows)
	if n == 1 {
		result.Status = fmt.Sprintf("1 row in set (%.2f sec)", duration.Seconds())
	} else {
		result.Status = fmt.Sprintf("%d rows in set (%.2f sec)", n, duration.Seconds())
	}

	return []*QueryResult{result}, nil
}

func (e *SQLExecute) runExec(statement string) ([]*QueryResult, error) {
	start := time.Now()
	res, err := e.db.Exec(statement)
	if err != nil {
		return nil, err
	}

	duration := time.Since(start)
	affected, _ := res.RowsAffected()

	// Track USE statements to update the current database.
	upper := strings.ToUpper(strings.TrimSpace(statement))
	if strings.HasPrefix(upper, "USE ") {
		parts := strings.Fields(statement)
		if len(parts) >= 2 {
			e.database = strings.Trim(parts[1], "`\"'")
		}
	}

	result := &QueryResult{
		Status:   fmt.Sprintf("Query OK, %d row(s) affected (%.2f sec)", affected, duration.Seconds()),
		Duration: duration,
	}
	return []*QueryResult{result}, nil
}

func formatValue(v interface{}) string {
	if v == nil {
		return "NULL"
	}
	switch val := v.(type) {
	case []byte:
		return string(val)
	case time.Time:
		if val.Hour() == 0 && val.Minute() == 0 && val.Second() == 0 {
			return val.Format("2006-01-02")
		}
		return val.Format("2006-01-02 15:04:05")
	case bool:
		if val {
			return "1"
		}
		return "0"
	default:
		return fmt.Sprintf("%v", val)
	}
}

// --- Metadata methods for auto-completion ---

func (e *SQLExecute) Databases() ([]string, error) {
	return e.queryColumn("SHOW DATABASES")
}

func (e *SQLExecute) Tables() ([]string, error) {
	return e.queryColumn("SHOW TABLES")
}

func (e *SQLExecute) TableColumns(table string) ([]string, error) {
	q := fmt.Sprintf(
		"SELECT COLUMN_NAME FROM INFORMATION_SCHEMA.COLUMNS "+
			"WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = '%s' "+
			"ORDER BY ORDINAL_POSITION",
		strings.ReplaceAll(table, "'", "''"),
	)
	return e.queryColumn(q)
}

func (e *SQLExecute) Functions() ([]string, error) {
	return e.queryColumn(
		"SELECT ROUTINE_NAME FROM INFORMATION_SCHEMA.ROUTINES " +
			"WHERE ROUTINE_SCHEMA = DATABASE() AND ROUTINE_TYPE = 'FUNCTION'",
	)
}

func (e *SQLExecute) Procedures() ([]string, error) {
	return e.queryColumn(
		"SELECT ROUTINE_NAME FROM INFORMATION_SCHEMA.ROUTINES " +
			"WHERE ROUTINE_SCHEMA = DATABASE() AND ROUTINE_TYPE = 'PROCEDURE'",
	)
}

func (e *SQLExecute) queryColumn(query string) ([]string, error) {
	if e.db == nil {
		return nil, fmt.Errorf("not connected")
	}
	rows, err := e.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []string
	for rows.Next() {
		var val string
		if err := rows.Scan(&val); err != nil {
			continue
		}
		results = append(results, val)
	}
	return results, nil
}

// --- Accessors ---

func (e *SQLExecute) Database() string      { return e.database }
func (e *SQLExecute) Host() string           { return e.host }
func (e *SQLExecute) Port() int              { return e.port }
func (e *SQLExecute) User() string           { return e.user }
func (e *SQLExecute) ServerVersion() string  { return e.serverInfo }
func (e *SQLExecute) ConnectionID() int64    { return e.connID }
func (e *SQLExecute) CharSet() string        { return e.charset }

// ChangeDatabase switches the connection to a different database.
func (e *SQLExecute) ChangeDatabase(name string) error {
	_, err := e.db.Exec("USE `" + strings.ReplaceAll(name, "`", "``") + "`")
	if err != nil {
		return err
	}
	e.database = name
	return nil
}

func (e *SQLExecute) Close() error {
	if e.db != nil {
		return e.db.Close()
	}
	return nil
}
