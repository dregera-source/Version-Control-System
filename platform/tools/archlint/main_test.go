package main

import (
	"fmt"
	"slices"
	"testing"
)

// TestViolations проверяет все правила на testdata/repo, где каждое нарушение
// заложено намеренно и помечено комментарием в исходном файле.
func TestViolations(t *testing.T) {
	vs, err := lint("testdata/repo")
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(vs))
	for _, v := range vs {
		got = append(got, fmt.Sprintf("%s:%d %s", v.File, v.Line, v.Rule))
	}
	want := []string{
		"adapters/git/git.go:5 adapter",
		"internal/agent/agent.go:5 agent",
		"internal/core/core.go:6 wiring",
		"internal/core/core.go:7 core",
		"internal/registry/api/api.go:5 api",
		"internal/registry/migrations/0001.sql:3 schema",  // таблица без схемы
		"internal/registry/migrations/0001.sql:4 schema",  // таблица в чужой схеме
		"internal/registry/migrations/0001.sql:6 schema",  // внешний ключ на чужую схему
		"internal/registry/migrations/0001.sql:7 schema",  // внешний ключ без схемы
		"internal/registry/migrations/0001.sql:11 schema", // индекс на таблице чужой схемы
		"internal/registry/migrations/0001.sql:12 schema", // создание чужой схемы
		"internal/registry/migrations/0001.sql:16 schema", // "Registry" ≠ registry
		"internal/source/source.go:4 module",
		"internal/source/source.go:6 module",
		"internal/source/source_test.go:3 module",
	}
	if !slices.Equal(got, want) {
		t.Errorf("нарушения не совпали.\nполучено:\n%s\nожидалось:\n%s", lines(got), lines(want))
		for _, v := range vs {
			t.Log(v)
		}
	}
}

// TestRepositoryClean не даёт влить код, нарушающий границы модулей:
// проверка входит в обычный go test ./...
func TestRepositoryClean(t *testing.T) {
	vs, err := lint("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		t.Error(v)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		dir  string
		want location
	}{
		{"internal/core/httpx", location{kind: kindCore}},
		{"internal/version", location{kind: kindCore}},
		{"internal/agent/net", location{kind: kindAgent}},
		{"internal/registry", location{kind: kindModule, module: "registry"}},
		{"internal/registry/api", location{kind: kindModule, module: "registry", api: true}},
		{"internal/registry/api/v2", location{kind: kindModule, module: "registry", api: true}},
		{"internal/registry/httpapi", location{kind: kindModule, module: "registry"}},
		{"adapters/source/git", location{kind: kindAdapter}},
		{"cmd/platformd", location{kind: kindOther}},
		{"internal", location{kind: kindOther}},
	}
	for _, c := range cases {
		if got := classify(c.dir); got != c.want {
			t.Errorf("classify(%q) = %+v, ожидалось %+v", c.dir, got, c.want)
		}
	}
}

func lines(ss []string) string {
	out := ""
	for _, s := range ss {
		out += "  " + s + "\n"
	}
	return out
}
