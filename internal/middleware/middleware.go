// Пакет middleware содержит HTTP-middleware.
// Реализуйте Auth, Logging и Recover самостоятельно.
package middleware

import (
	"context"
	"encoding/json"
	"gopherledger/internal/auth"
	"log"
	"net/http"
	"time"
)

// Auth проверяет токен из заголовка Authorization и помещает ID пользователя в контекст.
// Запросы без валидного токена получают ответ 401 Unauthorized.
//
// Что нужно сделать:
//   - прочитать токен из заголовка
//   - проверить токен через пакет auth
//   - поместить ID пользователя в контекст запроса
//   - передать управление следующему handler или вернуть 401

import "gopherledger/internal/handler"

//type contextKey string
//
//const CtxKeyUserID contextKey = "userID"

func Auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// реализуйте самостоятельно
		token := r.Header.Get("Authorization")
		userID, err := auth.ValidateToken(token)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			err := handler.ErrorResponse{Code: "UNAUTHORIZED", Message: "Вы не авторизованы. Авторизуйтесь, пожалуйста."}
			_ = json.NewEncoder(w).Encode(err)
			return
		}
		ctx := context.WithValue(r.Context(), handler.CtxKeyUserID, userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// statusRecorder оборачивает http.ResponseWriter для перехвата статус-кода.
// Используйте эту структуру в Logging.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

// Logging логирует метод, путь, статус ответа и время выполнения каждого запроса.
//
// Что нужно сделать:
//   - зафиксировать время начала запроса
//   - обернуть w в statusRecorder для перехвата статус-кода
//   - после выполнения handler записать лог
func Logging(loglevel string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// реализуйте самостоятельно
			start := time.Now()
			recorder := &statusRecorder{
				ResponseWriter: w,
				status:         http.StatusOK,
			}
			next.ServeHTTP(recorder, r)
			duration := time.Since(start)
			if loglevel == "debug" {
				log.Printf(
					"CLIENT: %s | %s %s | STATUS: %d | DURATION: %v | User-Agent: %s | Auth: %s",
					r.RemoteAddr,
					r.Method, r.URL.Path,
					recorder.status,
					duration,
					r.Header.Get("User-Agent"),
					r.Header.Get("Authorization"),
				)
			} else if loglevel == "info" {
				log.Printf(
					"METHOD: %s | PATH: %s | STATUS: %d | DURATION: %v",
					r.Method,
					r.URL.Path,
					recorder.status,
					duration,
				)
			}
		})
	}
}

// Recover перехватывает панику внутри handler, логирует её и возвращает
// клиенту ответ 500 Internal Server Error вместо того, чтобы уронить сервер.
//
// Что нужно сделать:
//   - добавить defer с вызовом recover()
//   - если паника произошла, залогировать её и отдать 500
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// реализуйте самостоятельно
		defer func() {
			if err := recover(); err != nil {
				log.Printf("Паника предотвращена: %v", err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
