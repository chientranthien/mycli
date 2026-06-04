package completer

import (
	"strings"
	"sync"

	"github.com/c-bata/go-prompt"

	"github.com/dbcli/mycli/internal/executor"
	"github.com/dbcli/mycli/internal/special"
)

// SQLCompleter provides context-aware SQL auto-completion.
type SQLCompleter struct {
	mu       sync.RWMutex
	exec     *executor.SQLExecute
	registry *special.Registry

	databases       []string
	tables          []string
	columns         map[string][]string // table → column names
	functions       []string
	smartCompletion bool
}

func New(exec *executor.SQLExecute, registry *special.Registry, smart bool) *SQLCompleter {
	return &SQLCompleter{
		exec:            exec,
		registry:        registry,
		columns:         make(map[string][]string),
		smartCompletion: smart,
	}
}

// RefreshMetadata fetches current database metadata for completions.
func (c *SQLCompleter) RefreshMetadata() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if dbs, err := c.exec.Databases(); err == nil {
		c.databases = dbs
	}
	if tables, err := c.exec.Tables(); err == nil {
		c.tables = tables
		c.columns = make(map[string][]string)
		for _, t := range tables {
			if cols, err := c.exec.TableColumns(t); err == nil {
				c.columns[t] = cols
			}
		}
	}
	if fns, err := c.exec.Functions(); err == nil {
		c.functions = fns
	}
}

// Complete is the callback for go-prompt.
func (c *SQLCompleter) Complete(d prompt.Document) []prompt.Suggest {
	text := d.TextBeforeCursor()
	word := d.GetWordBeforeCursor()
	if word == "" {
		return nil
	}

	c.mu.RLock()
	defer c.mu.RUnlock()

	if strings.HasPrefix(strings.TrimSpace(text), `\`) {
		return c.completeSpecial(word)
	}
	if c.smartCompletion {
		return c.contextComplete(text, word)
	}
	return c.simpleComplete(word)
}

// ---------------------------------------------------------------------------
// Completion strategies
// ---------------------------------------------------------------------------

func (c *SQLCompleter) completeSpecial(word string) []prompt.Suggest {
	var s []prompt.Suggest
	for name, cmd := range c.registry.Commands() {
		s = append(s, prompt.Suggest{Text: name, Description: cmd.Description})
	}
	return prompt.FilterHasPrefix(s, word, true)
}

func (c *SQLCompleter) simpleComplete(word string) []prompt.Suggest {
	return prompt.FilterHasPrefix(c.allSuggestions(), word, true)
}

func (c *SQLCompleter) contextComplete(text, word string) []prompt.Suggest {
	ctx := analyzeContext(text)
	var s []prompt.Suggest
	switch ctx {
	case ctxTable:
		s = c.tableSuggestions()
	case ctxDatabase:
		s = c.databaseSuggestions()
	case ctxColumn:
		s = append(c.columnSuggestions(), sqlKeywordSuggestions()...)
	case ctxFunction:
		s = append(c.userFunctionSuggestions(), builtinFunctionSuggestions()...)
	default:
		s = c.allSuggestions()
	}
	return prompt.FilterHasPrefix(s, word, true)
}

// ---------------------------------------------------------------------------
// Context analysis
// ---------------------------------------------------------------------------

type completionContext int

const (
	ctxKeyword completionContext = iota
	ctxTable
	ctxDatabase
	ctxColumn
	ctxFunction
)

func analyzeContext(text string) completionContext {
	upper := strings.ToUpper(strings.TrimSpace(text))
	words := strings.Fields(upper)
	if len(words) == 0 {
		return ctxKeyword
	}

	for i := len(words) - 1; i >= 0; i-- {
		switch words[i] {
		case "FROM", "JOIN", "INNER", "LEFT", "RIGHT", "CROSS", "FULL",
			"INTO", "UPDATE", "TABLE", "DESCRIBE", "DESC", "TRUNCATE",
			"ALTER", "DROP":
			return ctxTable
		case "USE", "DATABASE", "SCHEMA":
			return ctxDatabase
		case "SELECT", "WHERE", "AND", "OR", "ON", "SET", "HAVING",
			"ORDER", "GROUP", "BY", "CASE", "WHEN", "THEN", "ELSE",
			"VALUES", "BETWEEN", "LIKE", "IN", "NOT", "IS":
			return ctxColumn
		}
		if isSQLKeyword(words[i]) {
			return ctxKeyword
		}
	}
	return ctxKeyword
}

// ---------------------------------------------------------------------------
// Suggestion builders
// ---------------------------------------------------------------------------

func (c *SQLCompleter) allSuggestions() []prompt.Suggest {
	var s []prompt.Suggest
	s = append(s, sqlKeywordSuggestions()...)
	s = append(s, c.tableSuggestions()...)
	s = append(s, c.databaseSuggestions()...)
	s = append(s, c.columnSuggestions()...)
	s = append(s, c.userFunctionSuggestions()...)
	s = append(s, builtinFunctionSuggestions()...)
	return s
}

func (c *SQLCompleter) tableSuggestions() []prompt.Suggest {
	s := make([]prompt.Suggest, 0, len(c.tables))
	for _, t := range c.tables {
		s = append(s, prompt.Suggest{Text: t, Description: "Table"})
	}
	return s
}

func (c *SQLCompleter) databaseSuggestions() []prompt.Suggest {
	s := make([]prompt.Suggest, 0, len(c.databases))
	for _, db := range c.databases {
		s = append(s, prompt.Suggest{Text: db, Description: "Database"})
	}
	return s
}

func (c *SQLCompleter) columnSuggestions() []prompt.Suggest {
	seen := make(map[string]bool)
	var s []prompt.Suggest
	for tbl, cols := range c.columns {
		for _, col := range cols {
			if !seen[col] {
				s = append(s, prompt.Suggest{Text: col, Description: "Column (" + tbl + ")"})
				seen[col] = true
			}
		}
	}
	return s
}

func (c *SQLCompleter) userFunctionSuggestions() []prompt.Suggest {
	s := make([]prompt.Suggest, 0, len(c.functions))
	for _, f := range c.functions {
		s = append(s, prompt.Suggest{Text: f, Description: "Function"})
	}
	return s
}

// ---------------------------------------------------------------------------
// Static keyword / function lists
// ---------------------------------------------------------------------------

func isSQLKeyword(w string) bool {
	for _, kw := range sqlKeywords {
		if w == kw {
			return true
		}
	}
	return false
}

func sqlKeywordSuggestions() []prompt.Suggest {
	s := make([]prompt.Suggest, 0, len(sqlKeywords))
	for _, kw := range sqlKeywords {
		s = append(s, prompt.Suggest{Text: kw, Description: "keyword"})
	}
	return s
}

func builtinFunctionSuggestions() []prompt.Suggest {
	s := make([]prompt.Suggest, 0, len(builtinFunctions))
	for _, fn := range builtinFunctions {
		s = append(s, prompt.Suggest{Text: fn, Description: "function"})
	}
	return s
}

var sqlKeywords = []string{
	"SELECT", "FROM", "WHERE", "INSERT", "INTO", "VALUES", "UPDATE", "SET",
	"DELETE", "CREATE", "ALTER", "DROP", "TABLE", "DATABASE", "INDEX", "VIEW",
	"TRIGGER", "PROCEDURE", "FUNCTION", "IF", "EXISTS", "NOT", "NULL",
	"AND", "OR", "IN", "BETWEEN", "LIKE", "IS", "AS", "ON",
	"JOIN", "INNER", "LEFT", "RIGHT", "OUTER", "CROSS", "FULL",
	"UNION", "ALL", "DISTINCT", "GROUP", "BY", "HAVING", "ORDER",
	"ASC", "DESC", "LIMIT", "OFFSET", "CASE", "WHEN", "THEN", "ELSE", "END",
	"BEGIN", "COMMIT", "ROLLBACK", "SAVEPOINT",
	"GRANT", "REVOKE", "SHOW", "DESCRIBE", "EXPLAIN", "USE",
	"PRIMARY", "KEY", "FOREIGN", "REFERENCES", "UNIQUE", "CHECK",
	"DEFAULT", "AUTO_INCREMENT", "ENGINE", "CHARSET", "CHARACTER",
	"COLLATE", "CONSTRAINT", "ADD", "MODIFY", "CHANGE", "RENAME",
	"TRUNCATE", "WITH", "RECURSIVE", "PARTITION", "TEMPORARY",
	"REPLACE", "LOCK", "UNLOCK", "TABLES", "STATUS", "VARIABLES",
	"PROCESSLIST", "COLUMNS", "DATABASES", "SCHEMAS", "GRANTS",
	"WARNINGS", "ERRORS", "HAVING", "EXISTS", "ANY", "SOME",
	"TRUE", "FALSE", "BINARY", "VARBINARY", "BLOB", "TEXT",
	"INT", "INTEGER", "BIGINT", "SMALLINT", "TINYINT", "MEDIUMINT",
	"FLOAT", "DOUBLE", "DECIMAL", "NUMERIC", "CHAR", "VARCHAR",
	"DATE", "TIME", "DATETIME", "TIMESTAMP", "YEAR", "ENUM",
	"BOOLEAN", "BOOL", "BIT", "JSON", "GEOMETRY",
	"UNSIGNED", "SIGNED", "ZEROFILL", "AFTER", "FIRST",
	"CASCADE", "RESTRICT", "NO", "ACTION",
	"FORCE", "IGNORE", "LOW_PRIORITY", "HIGH_PRIORITY", "DELAYED",
	"STRAIGHT_JOIN", "SQL_CALC_FOUND_ROWS",
	"NATURAL", "USING", "INTERVAL", "DUPLICATE",
	"GLOBAL", "SESSION", "LOCAL", "LIKE",
}

var builtinFunctions = []string{
	"AVG", "BIT_AND", "BIT_OR", "BIT_XOR", "COUNT", "GROUP_CONCAT",
	"JSON_ARRAYAGG", "JSON_OBJECTAGG", "MAX", "MIN", "STD", "STDDEV",
	"STDDEV_POP", "STDDEV_SAMP", "SUM", "VAR_POP", "VAR_SAMP", "VARIANCE",
	"ABS", "ACOS", "ASIN", "ATAN", "ATAN2", "CEIL", "CEILING", "CONV",
	"COS", "COT", "CRC32", "DEGREES", "EXP", "FLOOR", "LN", "LOG",
	"LOG10", "LOG2", "MOD", "PI", "POW", "POWER", "RADIANS", "RAND",
	"ROUND", "SIGN", "SIN", "SQRT", "TAN", "TRUNCATE",
	"ASCII", "BIN", "BIT_LENGTH", "CHAR_LENGTH", "CHARACTER_LENGTH",
	"CONCAT", "CONCAT_WS", "ELT", "EXPORT_SET", "FIELD", "FIND_IN_SET",
	"FORMAT", "FROM_BASE64", "HEX", "INSTR", "LCASE", "LENGTH",
	"LOAD_FILE", "LOCATE", "LOWER", "LPAD", "LTRIM", "MAKE_SET",
	"MID", "OCT", "OCTET_LENGTH", "ORD", "QUOTE", "REPEAT",
	"REVERSE", "RPAD", "RTRIM", "SOUNDEX", "SPACE",
	"SUBSTR", "SUBSTRING", "SUBSTRING_INDEX", "TO_BASE64", "TRIM",
	"UCASE", "UNHEX", "UPPER", "WEIGHT_STRING",
	"ADDDATE", "ADDTIME", "CONVERT_TZ", "CURDATE", "CURRENT_DATE",
	"CURRENT_TIME", "CURRENT_TIMESTAMP", "CURTIME", "DATE_ADD",
	"DATE_FORMAT", "DATE_SUB", "DATEDIFF", "DAY", "DAYNAME",
	"DAYOFMONTH", "DAYOFWEEK", "DAYOFYEAR", "EXTRACT", "FROM_DAYS",
	"FROM_UNIXTIME", "GET_FORMAT", "HOUR", "LAST_DAY", "MAKEDATE",
	"MAKETIME", "MICROSECOND", "MINUTE", "MONTH", "MONTHNAME", "NOW",
	"PERIOD_ADD", "PERIOD_DIFF", "QUARTER", "SEC_TO_TIME", "SECOND",
	"STR_TO_DATE", "SUBDATE", "SUBTIME", "SYSDATE", "TIME_FORMAT",
	"TIME_TO_SEC", "TIMEDIFF", "TIMESTAMPADD", "TIMESTAMPDIFF",
	"TO_DAYS", "TO_SECONDS", "UNIX_TIMESTAMP", "UTC_DATE", "UTC_TIME",
	"UTC_TIMESTAMP", "WEEK", "WEEKDAY", "WEEKOFYEAR", "YEARWEEK",
	"CAST", "CONVERT", "IF", "IFNULL", "NULLIF", "COALESCE",
	"GREATEST", "LEAST", "ISNULL",
	"BENCHMARK", "CHARSET", "COERCIBILITY", "COLLATION", "CONNECTION_ID",
	"CURRENT_ROLE", "CURRENT_USER", "DATABASE", "FOUND_ROWS",
	"LAST_INSERT_ID", "ROW_COUNT", "SCHEMA", "SESSION_USER",
	"SYSTEM_USER", "USER", "VERSION",
	"BIN_TO_UUID", "UUID", "UUID_SHORT", "UUID_TO_BIN",
	"JSON_ARRAY", "JSON_OBJECT", "JSON_QUOTE", "JSON_CONTAINS",
	"JSON_CONTAINS_PATH", "JSON_DEPTH", "JSON_EXTRACT", "JSON_INSERT",
	"JSON_KEYS", "JSON_LENGTH", "JSON_MERGE_PATCH", "JSON_MERGE_PRESERVE",
	"JSON_PRETTY", "JSON_REMOVE", "JSON_REPLACE", "JSON_SEARCH",
	"JSON_SET", "JSON_STORAGE_SIZE", "JSON_TYPE", "JSON_UNQUOTE",
	"JSON_VALID", "JSON_VALUE",
	"MD5", "SHA1", "SHA2", "AES_DECRYPT", "AES_ENCRYPT",
}
