// Package httpx — общий HTTP-слой control plane: идентификатор запроса,
// журнал доступа, перехват паники, ошибки в формате RFC 9457 и корректная остановка.
package httpx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
	"unicode"

	"platform.example/platform/internal/core/ids"
	"platform.example/platform/internal/core/module"
	"platform.example/platform/internal/core/problem"
	"platform.example/platform/internal/core/reqctx"
)

// RequestIDHeader — заголовок с идентификатором запроса.
const RequestIDHeader = "X-Request-Id"

// Handler оборачивает mux общими обработчиками.
// Порядок снаружи внутрь: контекст запроса → журнал → перехват паники →
// ошибки маршрутизации в формате RFC 9457 → mux.
func Handler(mux *http.ServeMux, log *slog.Logger) http.Handler {
	var h http.Handler = mux
	h = routeErrors(h)
	h = recoverPanics(h, log)
	h = accessLog(h, log)
	h = requestContext(h)
	return h
}

// ErrorHandlers возвращает обработчики ошибок для сгенерированных HTTP-слоёв модулей.
func ErrorHandlers(log *slog.Logger) module.ErrorHandlers {
	return module.ErrorHandlers{
		Request: func(w http.ResponseWriter, r *http.Request, err error) {
			problem.Write(w, problem.BadRequest(r.Context(), err.Error()))
		},
		Response: func(w http.ResponseWriter, r *http.Request, err error) {
			log.ErrorContext(r.Context(), "handler error",
				"request_id", reqctx.From(r.Context()).ID, "path", r.URL.Path, "error", err)
			problem.Write(w, problem.Internal(r.Context()))
		},
	}
}

// Serve обслуживает запросы на addr, пока не отменён ctx, затем корректно останавливается.
func Serve(ctx context.Context, addr string, h http.Handler, log *slog.Logger) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	return ServeListener(ctx, ln, h, log)
}

// ServeListener — то же, что Serve, для готового ln.
func ServeListener(ctx context.Context, ln net.Listener, h http.Handler, log *slog.Logger) error {
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		// WriteTimeout не задан: потоковые ответы (логи, события) длятся долго.
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	log.Info("listening", "addr", ln.Addr().String())

	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

func requestContext(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(RequestIDHeader)
		if !validRequestID(id) {
			id = ids.New("req")
		}
		w.Header().Set(RequestIDHeader, id)
		ctx := reqctx.With(r.Context(), reqctx.Info{ID: id, Path: r.URL.Path})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// validRequestID принимает идентификатор клиента, если он короткий и печатный.
func validRequestID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for _, c := range id {
		if c > unicode.MaxASCII || !unicode.IsPrint(c) || c == ' ' {
			return false
		}
	}
	return true
}

func accessLog(next http.Handler, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		log.InfoContext(r.Context(), "request",
			"request_id", reqctx.From(r.Context()).ID,
			"method", r.Method,
			"path", r.URL.Path,
			"status", sw.status(),
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func recoverPanics(next http.Handler, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w}
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v == http.ErrAbortHandler {
				panic(v)
			}
			log.ErrorContext(r.Context(), "panic",
				"request_id", reqctx.From(r.Context()).ID,
				"path", r.URL.Path, "panic", fmt.Sprint(v), "stack", string(debug.Stack()))
			if !sw.wrote {
				problem.Write(sw, problem.Internal(r.Context()))
			}
		}()
		next.ServeHTTP(sw, r)
	})
}

// routeErrors заменяет текстовые ответы 404 и 405 стандартного ServeMux
// на ответы в формате RFC 9457. Ответы обработчиков модулей не затрагиваются:
// у них другой Content-Type.
func routeErrors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&routeErrorWriter{ResponseWriter: w, r: r}, r)
	})
}

type routeErrorWriter struct {
	http.ResponseWriter
	r           *http.Request
	wroteHeader bool
	replaced    bool
}

func (w *routeErrorWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	plain := strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain")
	switch {
	case plain && status == http.StatusNotFound:
		w.replaced = true
		problem.Write(w.ResponseWriter, problem.New(w.r.Context(), status, problem.CodeRouteNotFound,
			fmt.Sprintf("%s %s не соответствует ни одной конечной точке", w.r.Method, w.r.URL.Path)))
	case plain && status == http.StatusMethodNotAllowed:
		w.replaced = true
		p := problem.New(w.r.Context(), status, problem.CodeMethodNotAllowed,
			fmt.Sprintf("метод %s не поддерживается для %s", w.r.Method, w.r.URL.Path))
		if allow := w.Header().Get("Allow"); allow != "" {
			p = problem.WithHint(p, "Допустимые методы: "+allow)
		}
		problem.Write(w.ResponseWriter, p)
	default:
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *routeErrorWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.replaced {
		return len(b), nil // тело текстовой ошибки ServeMux отбрасывается
	}
	return w.ResponseWriter.Write(b)
}

func (w *routeErrorWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

type statusWriter struct {
	http.ResponseWriter
	code  int
	wrote bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wrote {
		w.code, w.wrote = code, true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.code, w.wrote = http.StatusOK, true
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *statusWriter) status() int {
	if !w.wrote {
		return http.StatusOK
	}
	return w.code
}
