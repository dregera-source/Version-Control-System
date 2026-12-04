// Command archlint проверяет границы модулей control plane (ADR-001, п. 4–5).
//
// Правила импорта Go-пакетов:
//
//	core     internal/core и internal/version не импортируют модули и агента.
//	module   Модуль импортирует другой модуль только через его пакет api.
//	api      Пакет api не импортирует внутренние пакеты модулей, в том числе своего.
//	agent    internal/agent импортирует из internal только ядро.
//	adapter  adapters/... импортирует из internal только ядро и пакеты api.
//	wiring   Адаптеры подключаются только в точке сборки: ядро, модули и агент их не импортируют.
//
// Правило для миграций internal/<модуль>/migrations/*.sql:
//
//	schema   Объекты создаются только в схеме с именем модуля; внешние ключи
//	         не ссылаются на чужие схемы.
//
// Каталоги cmd/, tools/ и test/ — точки сборки, для них ограничений нет.
//
// Использование:
//
//	go run ./tools/archlint [-root каталог]
//
// Код возврата: 0 — нарушений нет, 1 — есть нарушения, 2 — ошибка запуска.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func main() {
	root := flag.String("root", ".", "корень репозитория (каталог с go.mod)")
	flag.Parse()
	vs, err := lint(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "archlint:", err)
		os.Exit(2)
	}
	for _, v := range vs {
		fmt.Println(v)
	}
	if len(vs) > 0 {
		fmt.Fprintf(os.Stderr, "archlint: нарушений: %d\n", len(vs))
		os.Exit(1)
	}
}

// violation — одно нарушение границы.
type violation struct {
	File string // путь относительно корня, через /
	Line int
	Rule string
	Msg  string
}

func (v violation) String() string {
	return fmt.Sprintf("%s:%d: [%s] %s", v.File, v.Line, v.Rule, v.Msg)
}

// sharedRoots — каталоги internal/, которые относятся к ядру и доступны всем.
var sharedRoots = map[string]bool{"core": true, "version": true}

const agentRoot = "agent"

// lint проверяет репозиторий с корнем root.
func lint(root string) ([]violation, error) {
	modPath, err := readModulePath(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, err
	}
	var vs []violation
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if p != root && skipDir(name) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case strings.HasSuffix(name, ".go"):
			fv, err := checkGoFile(p, rel, modPath)
			if err != nil {
				return err
			}
			vs = append(vs, fv...)
		case strings.HasSuffix(name, ".sql"):
			if mod, ok := migrationModule(rel); ok {
				sv, err := checkSQLFile(p, rel, mod)
				if err != nil {
					return err
				}
				vs = append(vs, sv...)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(vs, func(i, j int) bool {
		if vs[i].File != vs[j].File {
			return vs[i].File < vs[j].File
		}
		return vs[i].Line < vs[j].Line
	})
	return vs, nil
}

func skipDir(name string) bool {
	return name == "testdata" || name == "vendor" || name == "node_modules" ||
		strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

func readModulePath(goMod string) (string, error) {
	f, err := os.Open(goMod)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if rest, ok := strings.CutPrefix(line, "module "); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`), nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", errors.New(goMod + ": не найдена директива module")
}

// kind — роль каталога в архитектуре.
type kind int

const (
	kindOther   kind = iota // cmd/, tools/, test/ и всё вне internal/ и adapters/
	kindCore                // internal/core, internal/version
	kindAgent               // internal/agent
	kindModule              // internal/<модуль>
	kindAdapter             // adapters/
)

type location struct {
	kind   kind
	module string // для kindModule
	api    bool   // для kindModule: пакет api модуля или вложенный в него
}

// classify определяет роль каталога rel (путь от корня, через /).
func classify(rel string) location {
	parts := strings.Split(rel, "/")
	switch {
	case parts[0] == "internal" && len(parts) >= 2:
		switch {
		case sharedRoots[parts[1]]:
			return location{kind: kindCore}
		case parts[1] == agentRoot:
			return location{kind: kindAgent}
		default:
			return location{kind: kindModule, module: parts[1], api: len(parts) >= 3 && parts[2] == "api"}
		}
	case parts[0] == "adapters":
		return location{kind: kindAdapter}
	}
	return location{kind: kindOther}
}

// checkImport возвращает правило и текст нарушения или пустое правило.
func checkImport(from, to location, imp string) (rule, msg string) {
	switch from.kind {
	case kindCore:
		switch to.kind {
		case kindModule, kindAgent:
			return "core", "ядро не зависит от модулей и агента: " + imp
		case kindAdapter:
			return "wiring", "адаптеры подключаются в cmd/, а не в ядре: " + imp
		}
	case kindAgent:
		switch to.kind {
		case kindModule:
			return "agent", "агент импортирует из internal только ядро: " + imp
		case kindAdapter:
			return "wiring", "адаптеры подключаются в cmd/, а не в агенте: " + imp
		}
	case kindModule:
		switch to.kind {
		case kindAgent:
			return "module", "модуль не импортирует агента: " + imp
		case kindAdapter:
			return "wiring", "адаптеры подключаются в cmd/, а не в модуле: " + imp
		case kindModule:
			if from.api && !to.api {
				return "api", "пакет api не импортирует внутренние пакеты модулей: " + imp
			}
			if to.module != from.module && !to.api {
				return "module", fmt.Sprintf("модуль %s обращается к внутреннему пакету модуля %s; используйте internal/%s/api: %s",
					from.module, to.module, to.module, imp)
			}
		}
	case kindAdapter:
		switch {
		case to.kind == kindAgent:
			return "adapter", "адаптер не импортирует агента: " + imp
		case to.kind == kindModule && !to.api:
			return "adapter", "адаптер импортирует из модулей только пакеты api: " + imp
		}
	}
	return "", ""
}

func checkGoFile(p, rel, modPath string) ([]violation, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, p, nil, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	from := classify(path.Dir(rel))
	if from.kind == kindOther {
		return nil, nil
	}
	var vs []violation
	for _, spec := range f.Imports {
		imp, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, err
		}
		relImp, ok := strings.CutPrefix(imp, modPath+"/")
		if !ok {
			continue // стандартная библиотека или внешняя зависимость
		}
		if rule, msg := checkImport(from, classify(relImp), imp); rule != "" {
			vs = append(vs, violation{File: rel, Line: fset.Position(spec.Pos()).Line, Rule: rule, Msg: msg})
		}
	}
	return vs, nil
}

// migrationModule возвращает имя модуля для файла internal/<модуль>/migrations/*.sql.
func migrationModule(rel string) (string, bool) {
	parts := strings.Split(rel, "/")
	if len(parts) != 4 || parts[0] != "internal" || parts[2] != "migrations" {
		return "", false
	}
	if sharedRoots[parts[1]] || parts[1] == agentRoot {
		return "", false
	}
	return parts[1], true
}

const ident = `("?[a-z_][a-z0-9_]*"?)`

var (
	reLineComment  = regexp.MustCompile(`--[^\n]*`)
	reBlockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	reCreate       = regexp.MustCompile(`(?i)\bcreate\s+(?:or\s+replace\s+)?(?:unlogged\s+)?(?:materialized\s+)?(?:table|view|sequence|type|function|procedure)\s+(?:if\s+not\s+exists\s+)?` + ident + `(\.)?`)
	reIndex        = regexp.MustCompile(`(?i)\bcreate\s+(?:unique\s+)?index\s+(?:concurrently\s+)?(?:if\s+not\s+exists\s+)?(?:"?[a-z_][a-z0-9_]*"?\s+)?on\s+(?:only\s+)?` + ident + `(\.)?`)
	reSchema       = regexp.MustCompile(`(?i)\bcreate\s+schema\s+(?:if\s+not\s+exists\s+)?` + ident)
	reReferences   = regexp.MustCompile(`(?i)\breferences\s+` + ident + `(\.)?`)
)

func checkSQLFile(p, rel, mod string) ([]violation, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	src := blank(reLineComment, blank(reBlockComment, string(b)))
	lineOf := func(off int) int { return strings.Count(src[:off], "\n") + 1 }
	// В PostgreSQL идентификатор без кавычек приводится к нижнему регистру,
	// а в кавычках — сохраняет регистр: "Registry" и registry — разные схемы.
	schemaOf := func(s string) string {
		if strings.HasPrefix(s, `"`) {
			return strings.Trim(s, `"`)
		}
		return strings.ToLower(s)
	}

	var vs []violation
	add := func(off int, msg string) {
		vs = append(vs, violation{File: rel, Line: lineOf(off), Rule: "schema", Msg: msg})
	}
	for _, re := range []*regexp.Regexp{reCreate, reIndex} {
		for _, m := range re.FindAllStringSubmatchIndex(src, -1) {
			name := src[m[2]:m[3]]
			switch {
			case m[4] < 0:
				add(m[0], fmt.Sprintf("объект %s создаётся без схемы; укажите %s.%s", name, mod, name))
			case schemaOf(name) != mod:
				add(m[0], fmt.Sprintf("объект создаётся в чужой схеме %s; модуль %s владеет только схемой %s", name, mod, mod))
			}
		}
	}
	for _, m := range reSchema.FindAllStringSubmatchIndex(src, -1) {
		if name := src[m[2]:m[3]]; schemaOf(name) != mod {
			add(m[0], fmt.Sprintf("модуль %s создаёт чужую схему %s", mod, name))
		}
	}
	for _, m := range reReferences.FindAllStringSubmatchIndex(src, -1) {
		name := src[m[2]:m[3]]
		switch {
		case m[4] < 0:
			add(m[0], fmt.Sprintf("внешний ключ на %s без схемы; укажите %s.%s", name, mod, name))
		case schemaOf(name) != mod:
			add(m[0], fmt.Sprintf("внешний ключ на чужую схему %s: соединений между схемами нет", name))
		}
	}
	return vs, nil
}

// blank заменяет совпадения re пробелами, сохраняя переводы строк и смещения.
func blank(re *regexp.Regexp, s string) string {
	return re.ReplaceAllStringFunc(s, func(m string) string {
		b := []byte(m)
		for i := range b {
			if b[i] != '\n' {
				b[i] = ' '
			}
		}
		return string(b)
	})
}
