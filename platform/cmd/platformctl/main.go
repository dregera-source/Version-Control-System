// Command platformctl — CLI Платформы.
//
// Каркас: только version и status. Полный CLI строится поверх Go SDK,
// сгенерированного из тех же спецификаций OpenAPI (срез 1 этапа 1).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"platform.example/platform/internal/core/httpapi"
	"platform.example/platform/internal/version"
)

const usage = `Использование: platformctl [флаги] <команда>

Команды:
  version   версия CLI
  status    версия и включённые модули сервера

Флаги:
`

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	server := getenv("PLATFORM_SERVER")
	if server == "" {
		server = "http://127.0.0.1:8080"
	}
	fs := flag.NewFlagSet("platformctl", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage); fs.PrintDefaults() }
	fs.StringVar(&server, "server", server, "адрес API (PLATFORM_SERVER)")
	output := fs.String("output", "table", "формат вывода: table или json")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *output != "table" && *output != "json" {
		fmt.Fprintf(stderr, "platformctl: недопустимый формат %q\n", *output)
		return 2
	}
	switch fs.Arg(0) {
	case "version":
		ver, commit := version.Info()
		fmt.Fprintln(stdout, "platformctl", ver, commit)
		return 0
	case "status":
		if err := status(server, *output, stdout); err != nil {
			fmt.Fprintln(stderr, "platformctl:", err)
			return 1
		}
		return 0
	default:
		fs.Usage()
		return 2
	}
}

func status(server, output string, stdout io.Writer) error {
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(strings.TrimRight(server, "/") + "/v1/capabilities")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("сервер ответил %s: %s", resp.Status, body)
	}
	var c httpapi.Capabilities
	if err := json.NewDecoder(resp.Body).Decode(&c); err != nil {
		return fmt.Errorf("ответ не разобран: %w", err)
	}
	if output == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(c)
	}
	fmt.Fprintf(stdout, "server   %s\nversion  %s\n\n", server, c.Version)
	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "MODULE\tAPI")
	for _, m := range c.Modules {
		fmt.Fprintf(tw, "%s\t%s\n", m.Name, m.ApiVersion)
	}
	return tw.Flush()
}
