package config

import (
	"os"
	"path/filepath"
	"strconv"

	"gopkg.in/ini.v1"
)

// Config holds all configuration settings read from the myclirc file.
type Config struct {
	Main            MainConfig
	FavoriteQueries map[string]string
	AliasDSN        map[string]string
}

// MainConfig holds the [main] section of the configuration file.
type MainConfig struct {
	SmartCompletion    bool
	MultiLine          bool
	DestructiveWarning string
	SyntaxStyle        string
	TableFormat        string
	Prompt             string
	PromptContinuation string
	HistoryFile        string
	AutoVerticalOutput bool
	KeywordCasing      string
	Pager              string
	Timing             bool
	LoginPath          string
}

func DefaultConfig() *Config {
	return &Config{
		Main: MainConfig{
			SmartCompletion:    true,
			MultiLine:          false,
			DestructiveWarning: "true",
			SyntaxStyle:        "monokai",
			TableFormat:        "ascii",
			Prompt:             `\d> `,
			PromptContinuation: "    -> ",
			HistoryFile:        "~/.mycli-history",
			AutoVerticalOutput: false,
			KeywordCasing:      "auto",
			Timing:             true,
		},
		FavoriteQueries: make(map[string]string),
		AliasDSN:        make(map[string]string),
	}
}

// LoadConfig reads the myclirc INI file from the given path. If path is empty,
// it defaults to ~/.myclirc. Missing files are silently ignored.
func LoadConfig(path string) (*Config, error) {
	cfg := DefaultConfig()

	if path == "" {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return cfg, nil
		}
		path = filepath.Join(homeDir, ".myclirc")
	}

	if _, err := os.Stat(path); os.IsNotExist(err) {
		return cfg, nil
	}

	iniCfg, err := ini.Load(path)
	if err != nil {
		return cfg, err
	}

	loadMainSection(iniCfg.Section("main"), &cfg.Main)
	loadMapSection(iniCfg.Section("favorite_queries"), cfg.FavoriteQueries)
	loadMapSection(iniCfg.Section("alias_dsn"), cfg.AliasDSN)

	return cfg, nil
}

func loadMainSection(sec *ini.Section, m *MainConfig) {
	if sec == nil {
		return
	}
	setters := map[string]func(string){
		"smart_completion":     func(v string) { m.SmartCompletion = parseBool(v, true) },
		"multi_line":           func(v string) { m.MultiLine = parseBool(v, false) },
		"destructive_warning":  func(v string) { m.DestructiveWarning = v },
		"syntax_style":         func(v string) { m.SyntaxStyle = v },
		"table_format":         func(v string) { m.TableFormat = v },
		"prompt":               func(v string) { m.Prompt = v },
		"prompt_continuation":  func(v string) { m.PromptContinuation = v },
		"history_file":         func(v string) { m.HistoryFile = v },
		"auto_vertical_output": func(v string) { m.AutoVerticalOutput = parseBool(v, false) },
		"keyword_casing":       func(v string) { m.KeywordCasing = v },
		"pager":                func(v string) { m.Pager = v },
		"timing":               func(v string) { m.Timing = parseBool(v, true) },
		"login_path":           func(v string) { m.LoginPath = v },
	}
	for name, setter := range setters {
		if key, err := sec.GetKey(name); err == nil {
			setter(key.String())
		}
	}
}

func loadMapSection(sec *ini.Section, m map[string]string) {
	if sec == nil {
		return
	}
	for _, key := range sec.Keys() {
		m[key.Name()] = key.String()
	}
}

func parseBool(s string, defaultVal bool) bool {
	b, err := strconv.ParseBool(s)
	if err != nil {
		return defaultVal
	}
	return b
}
