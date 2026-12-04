// Package reqctx переносит сведения о запросе через context.Context.
package reqctx

import "context"

type key struct{}

// Info — сведения о текущем запросе.
type Info struct {
	// ID — идентификатор запроса; возвращается клиенту в X-Request-Id
	// и в поле trace_id ошибок.
	ID string
	// Path — путь запроса; попадает в поле instance ошибок.
	Path string
}

// With возвращает контекст со сведениями о запросе.
func With(ctx context.Context, info Info) context.Context {
	return context.WithValue(ctx, key{}, info)
}

// From возвращает сведения о запросе; нулевое значение, если их нет.
func From(ctx context.Context) Info {
	info, _ := ctx.Value(key{}).(Info)
	return info
}
