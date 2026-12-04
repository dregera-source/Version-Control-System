// Command platformd — control plane Платформы.
//
// Это точка сборки (composition root): здесь создаются хранилища, модули
// и связи между ними. Только cmd/ может импортировать внутренние пакеты
// любых модулей; это проверяет tools/archlint.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"platform.example/platform/internal/core/config"
	"platform.example/platform/internal/core/httpx"
	"platform.example/platform/internal/core/module"
	"platform.example/platform/internal/core/system"
	"platform.example/platform/internal/registry"
	registrystore "platform.example/platform/internal/registry/store"
	"platform.example/platform/internal/source"
	sourcestore "platform.example/platform/internal/source/store"
	"platform.example/platform/internal/version"
)

// knownModules — модули в порядке запуска: зависимые идут после тех, от кого зависят.
var knownModules = []string{"registry", "source"}

func main() {
	if err := run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr); err != nil {
		if !errors.Is(err, errExitQuietly) {
			fmt.Fprintln(os.Stderr, "platformd:", err)
		}
		os.Exit(1)
	}
}

var errExitQuietly = errors.New("exit")

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	cfg, err := config.Load(args, getenv, stderr)
	if err != nil {
		return errExitQuietly // flag уже напечатал ошибку и справку
	}
	if cfg.ShowVersion {
		ver, commit := version.Info()
		fmt.Fprintln(stdout, "platformd", ver, commit)
		return nil
	}
	log := slog.New(slog.NewJSONHandler(stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))

	h, mods, err := newHandler(cfg.Modules, log)
	if err != nil {
		return err
	}
	names := make([]string, len(mods))
	for i, m := range mods {
		names[i] = m.Name()
	}
	ver, _ := version.Info()
	log.Info("starting", "version", ver, "modules", names)
	log.Warn("аутентификация ещё не реализована: не открывайте API в сеть", "listen", cfg.Listen)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return httpx.Serve(ctx, cfg.Listen, h, log)
}

// newHandler собирает включённые модули и общий HTTP-обработчик.
func newHandler(modulesSpec string, log *slog.Logger) (http.Handler, []module.Module, error) {
	mods, err := buildModules(modulesSpec)
	if err != nil {
		return nil, nil, err
	}
	mux := http.NewServeMux()
	eh := httpx.ErrorHandlers(log)
	system.New(mods).RegisterRoutes(mux, eh)
	for _, m := range mods {
		m.RegisterRoutes(mux, eh)
	}
	return httpx.Handler(mux, log), mods, nil
}

// buildModules создаёт выбранные модули и связывает их через публичные интерфейсы.
func buildModules(spec string) ([]module.Module, error) {
	selected, err := module.ParseSelection(spec, knownModules)
	if err != nil {
		return nil, err
	}
	var (
		mods []module.Module
		reg  *registry.Module
	)
	for _, name := range selected {
		switch name {
		case "registry":
			reg = registry.New(registrystore.NewMemory())
			mods = append(mods, reg)
		case "source":
			if reg == nil {
				// Когда модули научатся работать в разных процессах, здесь появится
				// удалённый клиент registry/api вместо ошибки.
				return nil, errors.New(`модулю "source" нужен модуль "registry"; включите оба`)
			}
			mods = append(mods, source.New(sourcestore.NewMemory(), reg.Projects()))
		default:
			return nil, fmt.Errorf("модуль %q известен, но не подключён в buildModules", name)
		}
	}
	return mods, nil
}
