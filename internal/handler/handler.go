// Пакет handler содержит HTTP-обработчики.
//
// Взаимодействие с бизнес-логикой осуществляется через интерфейс.
// Определите этот интерфейс здесь, по месту использования.
// Реализуйте все обработчики самостоятельно.
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gopherledger/internal/domain"
	"log"
	"net/http"
	"os"
	"time"
)

// Handler хранит зависимость от бизнес-логики.
// Замените interface{} на свой интерфейс.
type Service interface {
	RegisterUser(login, password string) (string, error)
	LoginUser(login, password string) (string, error)
	CreateOrder(userID int64, number string) (*domain.Order, error)
	GetUserOrders(userID int64) ([]domain.OrderForList, error)
	TopUpBalance(userID int64, cash float64) error
	GetBalance(userID int64) (domain.Balance, error)
	Withdraw(userID int64, number string, sum float64) error
	GetWithdrawals(userID int64) ([]domain.WithdrawalForList, error)
	GetSystemStats() *domain.SystemStats
	StartAccrualWorker(ctx context.Context)
}

type Handler struct {
	svc Service
}

// New создаёт Handler.
func New(svc Service) *Handler {
	return &Handler{svc: svc}
}

// ---------------------------------------------------------------------------
// Вспомогательные функции для ответов - предоставлены
// ---------------------------------------------------------------------------

// writeError записывает JSON-ответ с ошибкой.
// Клиент видит только userMsg. Внутренние детали пишутся только в лог.
// Прочитайте ТЗ и создайте структуру тела ответа самостоятельно.

type ErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeError(w http.ResponseWriter, status int, code, userMsg string, internalErr error) {
	if internalErr != nil {
		log.Printf("ошибка code=%s status=%d: %v", code, status, internalErr)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	err := ErrorResponse{Code: code, Message: userMsg}
	// TODO: создайте структуру ответа и сериализуйте её
	_ = json.NewEncoder(w).Encode(err)
}

// writeJSON записывает успешный JSON-ответ.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if status == http.StatusNoContent {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("writeJSON: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Обработчики - реализуйте самостоятельно
// ---------------------------------------------------------------------------

// Register обрабатывает POST /api/user/register.
// При успехе: 200 OK, заголовок Authorization с токеном.
// При дублировании логина: 409 Conflict.
// При некорректных данных: 400 Bad Request.

// mux.HandleFunc("/api/user/register", Register)
type registerLoginResponse struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		w.WriteHeader(http.StatusMethodNotAllowed)
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Разрешён только метод POST!", nil)
		return
	}
	var req registerLoginResponse
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "BAD_REQUEST", "Неверный формат JSON", err)
		return
	}
	token, err := h.svc.RegisterUser(req.Login, req.Password)
	if errors.Is(err, domain.ErrUserExists) {
		writeError(w, 409, "CONFLICT", "Пользователь с таким логином уже существует", err)
		return
	}
	if errors.Is(err, domain.ErrEmptyUser) {
		writeError(w, 422, "UNPROCESSABLE_ENTITY", "Не оставляйте поля пустыми!", err)
		return
	}
	if err != nil {
		writeError(w, 400, "BAD_REQUEST", "Неизвестная ошибка!", err)
		return
	}
	w.Header().Add("Authorization", token)
	log.Printf("token: %s", token)
	writeJSON(w, 200, map[string]string{"message": "Успешная регистрация"})
}

// Login обрабатывает POST /api/user/login.
// При успехе: 200 OK, заголовок Authorization с токеном.
// При неверных данных: 401 Unauthorized.

// mux.HandleFunc("/api/user/login", Login)
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Разрешён только метод POST!", nil)
		return
	}
	var req registerLoginResponse
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "BAD_REQUEST", "Неверный формат JSON", err)
	}
	token, err := h.svc.LoginUser(req.Login, req.Password)
	if err != nil {
		writeError(w, 401, "UNAUTHORIZED", "Неверные данные", err)
	} else {
		w.Header().Add("Authorization", token)
		log.Printf("token: %s", token)
		writeJSON(w, 200, map[string]string{"message": "Успешный вход на аккаунт"})
	}

}

// CreateOrder обрабатывает POST /api/user/orders.
// Тело запроса: номер заказа в виде обычного текста.
// 202 Accepted  - новый заказ принят в обработку.
// 200 OK        - заказ уже загружен этим пользователем.
// 409 Conflict  - заказ принадлежит другому пользователю.
// 422 Unprocessable Entity - номер не прошёл проверку Луна.
type createOrderResponse struct {
	Number string `json:"number"`
}

// mux.HandleFunc("/api/user/orders", CreateOrder)
func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Разрешён только метод POST!", nil)
		return
	}
	var req createOrderResponse
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "BAD_REQUEST", "Неверный формат JSON", err)
		return
	}
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Пользователь не авторизован", nil)
		return
	}
	_, err := h.svc.CreateOrder(userID, req.Number)
	switch {
	case err == nil:
		writeJSON(w, 202, map[string]string{"message": "Новый заказ принят в обработку"})
	case errors.Is(err, domain.ErrOrderExists):
		writeJSON(w, 200, map[string]string{"message": "Заказ уже загружен этим пользователем"})
	case errors.Is(err, domain.ErrOrderOwnedByUser):
		writeError(w, 409, "CONFLICT", "Заказ принадлежит другому пользователю", err)
	case errors.Is(err, domain.ErrInvalidOrder):
		writeError(w, 422, "UNPROCESSABLE_ENTITY", "Номер не прошёл проверку Луна", err)
	}
}

// GetOrders обрабатывает GET /api/user/orders.
// 200 OK с JSON-массивом заказов или 204 No Content если заказов нет.
func (h *Handler) GetOrders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Разрешён только метод Get!", nil)
		return
	}
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Пользователь не авторизован", nil)
		return
	}
	orders, err := h.svc.GetUserOrders(userID)
	if err == nil && len(orders) > 0 {
		writeJSON(w, 200, orders)
	}
	writeJSON(w, 204, nil)
}

type TopUpRequest struct {
	Cash float64 `json:"cash"`
}

// TopUpBalance обрабатывает POST /api/user/balance
func (h *Handler) TopUpBalance(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Разрешён только метод Get!", nil)
		return
	}
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Пользователь не авторизован", nil)
		return
	}
	var req TopUpRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "BAD_REQUEST", "Неверный формат JSON", err)
	}
	err := h.svc.TopUpBalance(userID, req.Cash)
	switch {
	case err == nil:
		writeJSON(w, 200, map[string]string{"message": "Успешное начисление"})
	case errors.Is(err, domain.ErrUserNotFound):
		writeError(w, 401, "UNAUTHORIZED", "Зарегистрируйтесь: у вас не открыт счёт.", err)
	}
}

// GetBalance обрабатывает GET /api/user/balance.
func (h *Handler) GetBalance(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Разрешён только метод Get!", nil)
		return
	}
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Пользователь не авторизован", nil)
		return
	}
	balance, err := h.svc.GetBalance(userID)
	if err != nil {
		writeError(w, http.StatusNotFound, "USER_NOT_FOUND", "Пользователь не найден", err)
	}
	msg := fmt.Sprintf("Баланс пользователя: %.2f. Потрачено: %.2f", balance.Current, balance.Withdrawn)
	writeJSON(w, 200, map[string]string{"info": msg})
}

// Withdraw обрабатывает POST /api/user/balance/withdraw.
// 200 OK при успехе.
// 402 Payment Required при нехватке баллов.
// 422 Unprocessable Entity при неверном номере заказа.
type WithdrawRequest struct {
	Number string  `json:"number"`
	Sum    float64 `json:"sum"`
}

func (h *Handler) Withdraw(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Разрешён только метод POST!", nil)
		return
	}
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Пользователь не авторизован", nil)
		return
	}
	var req WithdrawRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "BAD_REQUEST", "Неверный формат JSON", err)
	}
	err := h.svc.Withdraw(userID, req.Number, req.Sum)
	switch {
	case err == nil:
		writeJSON(w, 200, map[string]any{"message": "Успешное списание", "order": req.Number, "sum": req.Sum})
	case errors.Is(err, domain.ErrInsufficientFunds):
		writeError(w, 402, "PAYMENT_REQUIRED", "Недостаточно средств", err)
	case errors.Is(err, domain.ErrInvalidOrder):
		writeError(w, 422, "UNPROCESSABLE_ENTITY", "Номер не прошёл проверку Луна", err)
	}
}

// GetWithdrawals обрабатывает GET /api/user/withdrawals.
// 200 OK с массивом или 204 No Content если списаний нет.
func (h *Handler) GetWithdrawals(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Разрешён только метод Get!", nil)
		return
	}
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Пользователь не авторизован", nil)
		return
	}
	withdrawals, err := h.svc.GetWithdrawals(userID)
	if err == nil && len(withdrawals) > 0 {
		writeJSON(w, 200, withdrawals)
	}
	writeJSON(w, 204, map[string]string{"info": "No content"})
}

// ExportStats обрабатывает POST /api/stats/export.
// Собирает статистику системы и записывает её в текстовый файл stats.txt
// в корне проекта. Возвращает 200 OK при успехе.
//
// Файл должен содержать:
//   - общее число зарегистрированных пользователей
//   - общее число заказов и их распределение по статусам
//   - суммарное количество начисленных баллов
//   - суммарное количество списанных баллов
//   - время генерации отчёта
//
// Для работы с файлами используйте пакет os (неделя 8).
func (h *Handler) ExportStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Разрешён только метод Get!", nil)
		return
	}
	stats := h.svc.GetSystemStats()
	data, err := json.MarshalIndent(stats, "", "  ")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Ошибка кодирования", err)
		return
	}

	fileName := fmt.Sprintf("stats_%s.txt", time.Now().Format("2006-01-02_15-04-05"))

	err = os.WriteFile(fileName, data, 0644)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "REPORT_FAILED", "Записать не удалось", err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "exported", "file": fileName})
}

// ---------------------------------------------------------------------------
// Вспомогательная функция для работы с контекстом - предоставлена
// ---------------------------------------------------------------------------

type contextKey string

const CtxKeyUserID contextKey = "userID"

// UserIDFromContext извлекает ID аутентифицированного пользователя из контекста.
// Возвращает 0, false если значение отсутствует.
func UserIDFromContext(ctx context.Context) (int64, bool) {
	// реализуйте самостоятельно
	val := ctx.Value(CtxKeyUserID)
	userID, ok := val.(int64)

	return userID, ok
}
