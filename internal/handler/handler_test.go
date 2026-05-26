package handler

import (
	"context"
	"gopherledger/internal/domain"
	"net/http"
	"net/http/httptest"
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
type Order struct {
	Number     string    `json:"number"`
	Status     string    `json:"status"`
	Accrual    float64   `json:"accrual,omitempty"`
	UploadedAt time.Time `json:"uploaded_at"`
}

type Balance struct {
	Current   float64 `json:"current"`
	Withdrawn float64 `json:"withdrawn"`
}

type Withdrawal struct {
	Order       string    `json:"order"`
	Sum         float64   `json:"sum"`
	ProcessedAt time.Time `json:"processed_at"`
}

type fakeService struct {
	mock.Mock
}

// CreateOrder implements [Service].
func (f *fakeService) CreateOrder(userID int64, number string) (*domain.Order, error) {
	panic("unimplemented")
}

// GetBalance implements [Service].
func (f *fakeService) GetBalance(userID int64) (domain.Balance, error) {
	panic("unimplemented")
}

// GetSystemStats implements [Service].
func (f *fakeService) GetSystemStats() *domain.SystemStats {
	panic("unimplemented")
}

// GetUserOrders implements [Service].
func (f *fakeService) GetUserOrders(userID int64) ([]domain.Order, error) {
	panic("unimplemented")
}

// GetWithdrawals implements [Service].
func (f *fakeService) GetWithdrawals(userID int64) ([]*domain.Withdrawal, error) {
	panic("unimplemented")
}

// StartAccrualWorker implements [Service].
func (f *fakeService) StartAccrualWorker(ctx context.Context) {
	panic("unimplemented")
}

// TopUpBalance implements [Service].
func (f *fakeService) TopUpBalance(userID int64, cash float64) error {
	panic("unimplemented")
}

// Withdraw implements [Service].
func (f *fakeService) Withdraw(userID int64, number string, sum float64) error {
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
		if recorder.Code != http.StatusConflict {
			t.Fatalf("Ожидалась ошибка 422 из-за пустых полей регистрации: %v", recorder.Code)
		}
	})
}

//   - Login: успех, неверные данные
//
// LoginUser implements [Service].
func (f *fakeService) LoginUser(login string, password string) (string, error) {
	panic("unimplemented")
}

//   - CreateOrder: успех, неверный номер Луна, конфликты
//   - GetOrders: с заказами, без заказов
//   - GetBalance: успех

//   - Withdraw: успех, нехватка баллов
//   - GetWithdrawals: с записями, без записей
//   - ExportStats: успех, проверьте что файл создан на диске
