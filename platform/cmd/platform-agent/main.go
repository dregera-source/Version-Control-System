// Command platform-agent — агент узла (ADR-002).
//
// В каркасе только печатает версию: подключение к control plane, исполнение
// нагрузок и сеть появятся в срезах 1 и 4 этапа 1. Код агента будет жить
// в internal/agent и, по правилам tools/archlint, импортировать из internal только ядро.
package main

import (
	"flag"
	"fmt"
	"os"

	"platform.example/platform/internal/version"
)

func main() {
	showVersion := flag.Bool("version", false, "напечатать версию и выйти")
	flag.Parse()
	ver, commit := version.Info()
	if *showVersion {
		fmt.Println("platform-agent", ver, commit)
		return
	}
	fmt.Fprintln(os.Stderr, "platform-agent: агент ещё не реализован (этап 1, срезы 1 и 4)")
	os.Exit(2)
}
