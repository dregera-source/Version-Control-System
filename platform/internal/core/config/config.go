// Package config читает настройки platformd из флагов и переменных окружения.
// Флаг важнее переменной окружения, переменная — значения по умолчанию.
package config

import (
	"flag"
	"fmt"
	"io"
	"log/slog"
	"strings"
)

// Config — настройки control plane.
type Config struct {
	// Listen — адрес API. По умолчанию только localhost: аутентификации в каркасе ещё нет.
	Listen string
	// Modules — включённые модули: "all" или список через запятую.
	Modules string
	// LogLevel — уровень журнала: debug, info, warn, error.
	LogLevel slog.Level
	// ShowVersion — напечатать версию и выйти.
	ShowVersion bool
}

// Load разбирает args (без имени программы); getenv обычно os.Getenv.
func Load(args []string, getenv func(string) string, stderr io.Writer) (Config, error) {
	env := func(key, def string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return def
	}
	var (
		cfg   Config
		level string
	)
	fs := flag.NewFlagSet("platformd", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&cfg.Listen, "listen", env("PLATFORM_LISTEN", "127.0.0.1:8080"), "адрес API (PLATFORM_LISTEN)")
	fs.StringVar(&cfg.Modules, "modules", env("PLATFORM_MODULES", "all"), `включённые модули: "all" или список через запятую (PLATFORM_MODULES)`)
	fs.StringVar(&level, "log-level", env("PLATFORM_LOG_LEVEL", "info"), "уровень журнала: debug, info, warn, error (PLATFORM_LOG_LEVEL)")
	fs.BoolVar(&cfg.ShowVersion, "version", false, "напечатать версию и выйти")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	if fs.NArg() > 0 {
		return Config{}, fmt.Errorf("лишние аргументы: %s", strings.Join(fs.Args(), " "))
	}
	if err := cfg.LogLevel.UnmarshalText([]byte(level)); err != nil {
		return Config{}, fmt.Errorf("недопустимый уровень журнала %q", level)
	}
	return cfg, nil
}
