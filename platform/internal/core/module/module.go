// Package module задаёт контракт модуля control plane (ADR-001, п. 2).
//
// Модуль — самостоятельная единица со своим API, схемой БД и жизненным циклом.
// Все модули собираются в один бинарник; набор включённых задаётся флагом --modules.
package module

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// Module — модуль control plane.
type Module interface {
	// Name — имя модуля. Совпадает с именем каталога в internal/ и схемы PostgreSQL.
	Name() string
	// APIVersion — мажорная версия публичного API модуля, например "v1".
	APIVersion() string
	// RegisterRoutes регистрирует HTTP-маршруты модуля.
	RegisterRoutes(mux *http.ServeMux, eh ErrorHandlers)
	// Ready возвращает ошибку, если модуль не готов обслуживать запросы.
	Ready(ctx context.Context) error
}

// ErrorHandlers — обработчики ошибок, общие для всех сгенерированных HTTP-слоёв.
type ErrorHandlers struct {
	// Request вызывается, когда запрос не удалось разобрать.
	Request func(w http.ResponseWriter, r *http.Request, err error)
	// Response вызывается, когда обработчик вернул ошибку вместо ответа.
	Response func(w http.ResponseWriter, r *http.Request, err error)
}

// ParseSelection разбирает значение флага --modules: "all" или список имён через запятую.
// Возвращает выбранные имена в порядке known.
func ParseSelection(spec string, known []string) ([]string, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" || spec == "all" {
		return slices.Clone(known), nil
	}
	want := map[string]bool{}
	for _, name := range strings.Split(spec, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if !slices.Contains(known, name) {
			return nil, fmt.Errorf("неизвестный модуль %q; доступны: %s", name, strings.Join(known, ", "))
		}
		want[name] = true
	}
	if len(want) == 0 {
		return nil, fmt.Errorf("не выбран ни один модуль")
	}
	var out []string
	for _, name := range known {
		if want[name] {
			out = append(out, name)
		}
	}
	return out, nil
}
