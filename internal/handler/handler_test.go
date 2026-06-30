package handler

import (
	"context"
	"encoding/json"
	"gopherledger/internal/domain"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
)

// Напишите тесты для HTTP-обработчиков.
//
// Используйте пакет net/http/httptest:
// https://pkg.go.dev/net/http/httptest
//
// Для тестирования без реального сервиса реализуйте fakeService,
// который реализует локальный интерфейс service.

type fakeService struct {
	mock.Mock
}

// Покройте тестами минимум:

// - Register: успех, дублирование логина, пустые поля
func (f *fakeService) RegisterUser(login string, password string) (string, error) {
	args := f.Called(login, password)
	if args.Get(0) == nil {
		return "", args.Error(1)
	}
	return args.Get(0).(string), args.Error(1)
}
func TestHandler_Register(t *testing.T) {
	svc := new(fakeService)
	h := New(svc)
	login := "Keria"
	password := "1234567s"

	svc.On("RegisterUser", login, password).Return("token", nil)
	svc.On("RegisterUser", "again", password).Return("", domain.ErrUserExists)
	svc.On("RegisterUser", "", "").Return("", domain.ErrEmptyUser)
	t.Run("Успешная регистрация", func(t *testing.T) {
		jsonString := `{"login":"` + login + `","password":"` + password + `"}`
		body := strings.NewReader(jsonString)
		req := httptest.NewRequest(http.MethodPost, "/api/user/register", body)
		req.Header.Set("Content-Type", "application/json")

		recorder := httptest.NewRecorder()
		h.Register(recorder, req)
		if recorder.Code != http.StatusOK {
			t.Fatalf("Не удалось зарегистрировать нового пользователя, а должно было получиться: %v", recorder.Code)
		}
	})
	t.Run("Дублирование логина", func(t *testing.T) {
		jsonString := `{"login":"` + "again" + `","password":"` + password + `"}`
		body := strings.NewReader(jsonString)
		req := httptest.NewRequest(http.MethodPost, "/api/user/register", body)
		req.Header.Set("Content-Type", "application/json")

		recorder := httptest.NewRecorder()
		h.Register(recorder, req)
		if recorder.Code != http.StatusConflict {
			t.Fatalf("Ожидалась ошибка 409 из-за повторной регистрации: %v", recorder.Code)
		}
	})
	t.Run("Пустые поля для регистрации", func(t *testing.T) {
		jsonString := `{"login":"` + "" + `","":"` + password + `"}`
		body := strings.NewReader(jsonString)
		req := httptest.NewRequest(http.MethodPost, "/api/user/register", body)
		req.Header.Set("Content-Type", "application/json")

		recorder := httptest.NewRecorder()
		h.Register(recorder, req)
		if recorder.Code != http.StatusUnprocessableEntity {
			t.Fatalf("Ожидалась ошибка 422 из-за пустых полей регистрации: %v", recorder.Code)
		}
	})
}

// - Login: успех, неверные данные
func (f *fakeService) LoginUser(login string, password string) (string, error) {
	args := f.Called(login, password)
	if args.Get(0) == nil {
		return "", args.Error(1)
	}
	return args.Get(0).(string), args.Error(1)
}
func TestHandler_Login(t *testing.T) {
	svc := new(fakeService)
	h := New(svc)
	login := "Keria"
	password := "1234567s"

	tests := []struct {
		name       string
		jsonBody   string
		wantStatus int
	}{
		{
			name:       "Успешный вход в систему",
			jsonBody:   `{"login":"` + login + `","password":"` + password + `"}`,
			wantStatus: http.StatusOK,
		},
		{
			name:       "Неверный логин",
			jsonBody:   `{"login":"donot","password":"invalid"}`,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "Неверный пароль",
			jsonBody:   `{"login":"` + login + `","password":"invalid"}`,
			wantStatus: http.StatusUnauthorized,
		},
	}
	svc.On("LoginUser", login, password).Return("fake-token", nil)
	svc.On("LoginUser", "donot", "invalid").Return("", domain.ErrUserNotFound)
	svc.On("LoginUser", login, "invalid").Return("", domain.ErrInvalidPassword)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := strings.NewReader(tt.jsonBody)
			req := httptest.NewRequest(http.MethodPost, "/api/user/login", body)
			req.Header.Set("Content-Type", "application/json")
			recorder := httptest.NewRecorder()
			h.Login(recorder, req)
			if recorder.Code != tt.wantStatus {
				t.Errorf("Ожидали статус %d, получили %d", tt.wantStatus, recorder.Code)
			}

		})
	}
}

// - CreateOrder: успех, неверный номер Луна, конфликты
func (f *fakeService) CreateOrder(userID int64, number string) (*domain.Order, error) {
	args := f.Called(userID, number)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Order), args.Error(1)
}

func TestHandler_CreateOrder(t *testing.T) {
	svc := new(fakeService)
	h := New(svc)

	tests := []struct {
		name       string
		jsonBody   string
		wantStatus int
		userID     int64
	}{
		{
			name:       "Успешное создание заказа",
			jsonBody:   `{"number":"79927398713"}`,
			wantStatus: http.StatusAccepted,
			userID:     1,
		},
		{
			name:       "Неверный номер Луна",
			jsonBody:   `{"number":"123abc"}`,
			wantStatus: http.StatusUnprocessableEntity,
			userID:     1,
		},
		{
			name:       "Конфликты",
			jsonBody:   `{"number":"79927398713"}`,
			wantStatus: http.StatusConflict,
			userID:     2,
		},
	}

	svc.On("CreateOrder", int64(1), "79927398713").Return(&domain.Order{}, nil)
	svc.On("CreateOrder", int64(1), "123abc").Return(nil, domain.ErrInvalidOrder)
	svc.On("CreateOrder", int64(2), "79927398713").Return(nil, domain.ErrOrderOwnedByUser)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := strings.NewReader(tt.jsonBody)
			req := httptest.NewRequest(http.MethodPost, "/api/order", body)
			ctx := req.Context()
			ctx = context.WithValue(ctx, CtxKeyUserID, tt.userID)
			req = req.WithContext(ctx)
			req.Header.Set("Content-Type", "application/json")
			recorder := httptest.NewRecorder()
			h.CreateOrder(recorder, req)
			if recorder.Code != tt.wantStatus {
				t.Errorf("Ожидали статус %d, получили %d", tt.wantStatus, recorder.Code)
			}
		})
	}
}

// - GetOrders: с заказами, без заказов
func (f *fakeService) GetUserOrders(userID int64) ([]domain.OrderForList, error) {
	args := f.Called(userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]domain.OrderForList), args.Error(1)
}

func TestHandler_GetUserOrders(t *testing.T) {
	svc := new(fakeService)
	h := New(svc)
	tests := []struct {
		name       string
		wantStatus int
		userID     int64
	}{
		{
			name:       "С заказами",
			wantStatus: http.StatusOK,
			userID:     1,
		},
		{
			name:       "Без заказов",
			wantStatus: http.StatusNoContent,
			userID:     2,
		},
	}

	svc.On("GetUserOrders", int64(1)).Return([]domain.OrderForList{
		{
			Number:      "79927398713",
			Status:      domain.OrderStatusNew,
			Uploaded_at: time.Now().UTC().Truncate(time.Second),
		},
	}, nil)
	svc.On("GetUserOrders", int64(2)).Return([]domain.OrderForList{}, nil)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/user/orders", nil)
			ctx := req.Context()
			ctx = context.WithValue(ctx, CtxKeyUserID, tt.userID)
			req = req.WithContext(ctx)
			recorder := httptest.NewRecorder()
			h.GetOrders(recorder, req)
			if recorder.Code != tt.wantStatus {
				t.Errorf("Ожидали статус %d, получили %d", tt.wantStatus, recorder.Code)
			}
			if tt.wantStatus == http.StatusOK {
				respBody := recorder.Body.String()
				if respBody == "" {
					t.Errorf("Ожидался JSON с данными, но тело ответа пустое")
				}
				t.Logf("Хендлер вернул JSON: %s", respBody)
			}
		})
	}
}

// - GetBalance: успех
func (f *fakeService) GetBalance(userID int64) (domain.Balance, error) {
	args := f.Called(userID)
	return args.Get(0).(domain.Balance), args.Error(1)
}

func TestHandler_GetBalance(t *testing.T) {
	svc := new(fakeService)
	h := New(svc)

	svc.On("GetBalance", int64(1)).Return(domain.Balance{}, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/balance", nil)
	ctx := req.Context()
	ctx = context.WithValue(ctx, CtxKeyUserID, int64(1))
	req = req.WithContext(ctx)
	recorder := httptest.NewRecorder()
	h.GetBalance(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Errorf("Ожидали статус 200, получили %d", recorder.Code)
	}
}

// - Withdraw: успех, нехватка баллов
func (f *fakeService) Withdraw(userID int64, number string, sum float64) error {
	args := f.Called(userID, number, sum)
	return args.Error(0)
}

func TestHandler_Withdraw(t *testing.T) {
	svc := new(fakeService)
	h := New(svc)

	svc.On("Withdraw", int64(1), "79927398713", float64(30)).Return(nil)
	svc.On("Withdraw", int64(1), "79927398713", float64(100)).Return(domain.ErrInsufficientFunds)

	tests := []struct {
		name       string
		jsonBody   string
		wantStatus int
	}{
		{
			name:       "Успешное списание",
			jsonBody:   `{"number":"79927398713", "sum":30}`,
			wantStatus: http.StatusOK,
		},
		{
			name:       "Недостаточно средств",
			jsonBody:   `{"number":"79927398713", "sum":100}`,
			wantStatus: http.StatusPaymentRequired,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := strings.NewReader(tt.jsonBody)
			req := httptest.NewRequest(http.MethodPost, "/api/user/withdraw", body)
			ctx := req.Context()
			ctx = context.WithValue(ctx, CtxKeyUserID, int64(1))
			req = req.WithContext(ctx)
			recorder := httptest.NewRecorder()
			h.Withdraw(recorder, req)
			if recorder.Code != tt.wantStatus {
				t.Errorf("Ожидали статус %d, получили %d", tt.wantStatus, recorder.Code)
			}
		})
	}
}

// - GetWithdrawals: с записями, без записей
func (f *fakeService) GetWithdrawals(userID int64) ([]domain.WithdrawalForList, error) {
	args := f.Called(userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]domain.WithdrawalForList), args.Error(1)
}

func TestHandler_GetWithdrawals(t *testing.T) {
	svc := new(fakeService)
	h := New(svc)

	svc.On("GetWithdrawals", int64(1)).Return([]domain.WithdrawalForList{
		{
			Order:        "79927398713",
			Sum:          30,
			Processed_at: time.Now().UTC().Truncate(time.Second),
		},
	}, nil)
	svc.On("GetWithdrawals", int64(2)).Return([]domain.WithdrawalForList{}, nil)

	tests := []struct {
		name       string
		userID     int64
		wantStatus int
	}{
		{
			name:       "С записями",
			userID:     1,
			wantStatus: http.StatusOK,
		},
		{
			name:       "Без записей",
			userID:     2,
			wantStatus: http.StatusNoContent,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/user/withdrawals", nil)
			ctx := req.Context()
			ctx = context.WithValue(ctx, CtxKeyUserID, tt.userID)
			req = req.WithContext(ctx)
			recorder := httptest.NewRecorder()
			h.GetWithdrawals(recorder, req)
			if recorder.Code != tt.wantStatus {
				t.Errorf("Ожидали статус %d, получили %d", tt.wantStatus, recorder.Code)
			}
			if tt.wantStatus == http.StatusOK {
				respBody := recorder.Body.String()
				if respBody == "" {
					t.Errorf("Ожидался JSON с данными, но тело ответа пустое")
				}
				t.Logf("Хендлер вернул JSON: %s", respBody)
			}
		})
	}
}

// - ExportStats: успех, проверьте что файл создан на диске
func (f *fakeService) GetSystemStats() *domain.SystemStats {
	args := f.Called()
	if args.Get(0) == nil {
		return nil
	}
	return args.Get(0).(*domain.SystemStats)
}

func TestHandler_ExportStats(t *testing.T) {
	svc := new(fakeService)
	h := New(svc)
	svc.On("GetSystemStats").Return(&domain.SystemStats{
		TotalUsers: 0, TotalOrders: 0, OrdersByStatus: map[string]int{},
		TotalAccrual: 0.0, TotalWithdrawn: 0.0})
	req := httptest.NewRequest(http.MethodPost, "/api/stats/export", nil)
	recorder := httptest.NewRecorder()
	h.ExportStats(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Errorf("Ожидали статус 200, получили %d", recorder.Code)
	}
	if recorder.Code == http.StatusOK {
		var response map[string]string
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("Не удалось распарсить JSON ответа: %v", err)
		}
		fileName := response["file"]

		if fileName == "" {
			t.Fatalf("В ответе сервера пришло пустое имя файла")
		}

		if _, err := os.Stat(fileName); os.IsNotExist(err) {
			t.Fatalf("Файл %s не найден на диске", fileName)
		}
		_ = os.Remove(fileName)
	}
}

// StartAccrualWorker implements [Service].
func (f *fakeService) StartAccrualWorker(ctx context.Context) {
	panic("unimplemented")
}

// TopUpBalance implements [Service].
func (f *fakeService) TopUpBalance(userID int64, cash float64) error {
	panic("unimplemented")
}

// processAllPendingOrders implements [Service].
func (f *fakeService) processAllPendingOrders(ctx context.Context) {
	panic("unimplemented")
}

// processOrder implements [Service].
func (f *fakeService) processOrder(ctx context.Context, number string) {
	panic("unimplemented")
}
