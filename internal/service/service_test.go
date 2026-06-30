package service

// Напишите тесты для бизнес-логики.
import (
	"testing"

	"github.com/stretchr/testify/mock"

	"gopherledger/internal/domain"
)

// Для тестирования без реального хранилища реализуйте fakeStore -
// структуру, которая реализует интерфейс, определённый вами в пакете service.
// (domain.Repository в проекте отсутствует - интерфейс определяете вы сами)
type fakeStore struct {
	mock.Mock
}

// CreateUser implements [Repository].
func (f *fakeStore) CreateUser(login string, passwordHash string) (*domain.User, error) {
	args := f.Called(login, passwordHash)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.User), args.Error(1)
}

// Покройте тестами минимум:
//   - RegisterUser: успех, повторная регистрация
func TestRegisterUser(t *testing.T) {
	login := "Keria"
	password := "1234567s"
	passwordHash := HashPassword("1234567s")
	repo := new(fakeStore)
	svc := New(repo)
	repo.On("CreateUser", login, passwordHash).Return(&domain.User{ID: 1}, nil)
	repo.On("CreateUser", "again", passwordHash).Return(nil, domain.ErrUserExists)
	t.Run("Успешная регистрация", func(t *testing.T) {
		_, err := svc.RegisterUser(login, password)
		if err != nil {
			t.Fatalf("Не удалось зарегистрировать нового пользователя, а должно было получиться: %v", err)
		}
	})

	t.Run("Повторная регистрация", func(t *testing.T) {
		_, err := svc.RegisterUser("again", password)
		if err != domain.ErrUserExists {
			t.Fatal("Ожидалась ошибка из-за повторной регистрации", err)
		}
	})
}

// CreateOrder implements [Repository].
func (f *fakeStore) CreateOrder(userID int64, number string) (*domain.Order, error) {
	args := f.Called(userID, number)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Order), args.Error(1)
}

// - CreateOrder: успех, неверный номер Луна, повторная загрузка тем же пользователем, другим пользователем
func TestCreateOrder(t *testing.T) {
	repo := new(fakeStore)
	svc := New(repo)
	userID := int64(1)
	number := "79927398713"
	repo.On("CreateOrder", userID, number).Return(&domain.Order{}, nil)
	repo.On("CreateOrder", int64(11), number).Return(nil, domain.ErrOrderOwnedByUser)
	repo.On("CreateOrder", int64(2), number).Return(nil, domain.ErrOrderExists)
	t.Run("Успешное создание заказа", func(t *testing.T) {
		_, err := svc.CreateOrder(userID, number)
		if err != nil {
			t.Fatalf("Заказ должен был успешно создаться: %v", err)
		}
	})
	t.Run("Неверный номер Луна", func(t *testing.T) {
		_, err := svc.CreateOrder(int64(userID), "123abcd")
		if err != domain.ErrInvalidOrder {
			t.Fatal("Должна была возникнуть ошибку из-за инвалидации Луны")
		}
	})
	t.Run("Повторное создание заказа тем же пользователем", func(t *testing.T) {
		_, err := svc.CreateOrder(int64(11), number)
		if err != domain.ErrOrderOwnedByUser {
			t.Fatal("Должна была возникнуть ошибку из-за повторения заказа тем же пользователем")
		}
	})
	t.Run("Повторное создание заказа другим пользователем", func(t *testing.T) {
		_, err := svc.CreateOrder(int64(2), number)
		if err != domain.ErrOrderExists {
			t.Fatal("Должна была возникнуть ошибку из-за повторения заказа другим пользователем")
		}
	})
}

// GetUserByLogin implements [Repository].
func (f *fakeStore) GetUserByLogin(login string) (*domain.User, error) {
	args := f.Called(login)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.User), args.Error(1)
}

// - LoginUser: успех, неверный пароль, несуществующий пользователь
func TestLoginUser(t *testing.T) {
	repo := new(fakeStore)
	svc := New(repo)
	login := "Keria"
	password := "1234567s"
	passwordHash := HashPassword(password)
	repo.On("GetUserByLogin", login).Return(&domain.User{PasswordHash: passwordHash}, nil)
	repo.On("GetUserByLogin", "Sayana").Return(&domain.User{}, domain.ErrUserNotFound)
	t.Run("Успешный вход в систему", func(t *testing.T) {
		_, err := svc.LoginUser(login, password)
		if err != nil {
			t.Fatalf("Не удалось зайти в систему, а должно было получиться: %v", err)
		}
	})
	t.Run("Неверный пароль", func(t *testing.T) {
		_, err := svc.LoginUser(login, "1234")
		if err != domain.ErrInvalidPassword {
			t.Fatal("Должна была возникнуть ошибка из-за неверного пароля")
		}
	})
	t.Run("Несуществующий пользователь", func(t *testing.T) {
		_, err := svc.LoginUser("Sayana", password)
		if err != domain.ErrUserNotFound {
			t.Fatal("Должна была возникнуть ошибка из-за не зарегистрированного логина")
		}
	})
}

// Withdraw implements [Repository].
func (f *fakeStore) Withdraw(userID int64, orderNumber string, sum float64) error {
	args := f.Called(userID, orderNumber, sum)
	return args.Error(0)
}

// - Withdraw: успех, нехватка баллов, неверный номер Луна
func TestWithdraw(t *testing.T) {
	repo := new(fakeStore)
	svc := New(repo)
	number := "79927398713"
	repo.On("Withdraw", int64(1), number, float64(60)).Return(nil)
	repo.On("Withdraw", int64(1), number, float64(121)).Return(domain.ErrInsufficientFunds)

	t.Run("Успешное списание", func(t *testing.T) {
		err := svc.Withdraw(int64(1), number, float64(60))
		if err != nil {
			t.Fatalf("Списание должно было быть успешным: %v", err)
		}
	})
	t.Run("Нехватка баллов на балансе", func(t *testing.T) {
		err := svc.Withdraw(int64(1), number, float64(121))
		if err != domain.ErrInsufficientFunds {
			t.Fatal("Должна была возникнуть ошибка о нехватке средств")
		}
	})
	t.Run("Неверный номер Луна", func(t *testing.T) {
		err := svc.Withdraw(int64(1), "123abc", float64(60))
		if err != domain.ErrInvalidOrder {
			t.Fatal("Должна была возникнуть ошибка о неверном номере заказа")
		}
	})
}

// Неиспользуемые функции, требуемые интерфейса
// GetBalance implements [Repository].
func (f *fakeStore) GetBalance(userID int64) (*domain.Balance, error) {
	panic("unimplemented")
}

// GetOrdersForProcessing implements [Repository].
func (f *fakeStore) GetOrdersForProcessing() ([]domain.Order, error) {
	panic("unimplemented")
}

// GetSystemStats implements [Repository].
func (f *fakeStore) GetSystemStats() *domain.SystemStats {
	panic("unimplemented")
}

// GetUserOrders implements [Repository].
func (f *fakeStore) GetUserOrders(userID int64) ([]domain.OrderForList, error) {
	panic("unimplemented")
}

// GetWithdrawals implements [Repository].
func (f *fakeStore) GetWithdrawals(userID int64) ([]domain.WithdrawalForList, error) {
	panic("unimplemented")
}

// TopUpBalance implements [Repository].
func (f *fakeStore) TopUpBalance(userID int64, cash float64) error {
	panic("unimplemented")
}

// UpdateOrderStatus implements [Repository].
func (f *fakeStore) UpdateOrderStatus(number string, status string, accrual float64) error {
	panic("unimplemented")
}
