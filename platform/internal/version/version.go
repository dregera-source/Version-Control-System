// Package version сообщает версию сборки.
//
// Version и Commit задаются при сборке:
//
//	go build -ldflags "-X platform.example/platform/internal/version.Version=0.1.0"
package version

import "runtime/debug"

var (
	// Version — версия выпуска; "0.0.0-dev" для локальных сборок.
	Version = "0.0.0-dev"
	// Commit — ревизия исходного кода. Если не задана, берётся из сведений о сборке Go.
	Commit = ""
)

// Info возвращает версию и ревизию сборки.
func Info() (version, commit string) {
	commit = Commit
	if commit == "" {
		if bi, ok := debug.ReadBuildInfo(); ok {
			for _, s := range bi.Settings {
				if s.Key == "vcs.revision" {
					commit = s.Value
				}
			}
		}
	}
	return Version, commit
}
