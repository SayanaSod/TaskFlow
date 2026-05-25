package service

// Напишите тесты для бизнес-логики.
import (
	"testing"

	"gopherledger/internal/domain"
	"gopherledger/internal/store"
)

// Для тестирования без реального хранилища реализуйте fakeStore -
// структуру, которая реализует интерфейс, определённый вами в пакете service.
// (domain.Repository в проекте отсутствует - интерфейс определяете вы сами)

// Покройте тестами минимум:
//   - RegisterUser: успех, повторная регистрация
func TestRegisterUser(t *testing.T) {
	repo := store.New()
	svc := New(repo)
	login := "Keria"
	password := "1234567s"

	t.Run("Успешная регистрация", func(t *testing.T) {
		_, err := svc.RegisterUser(login, password)
		if err != nil {
			t.Fatalf("Не удалось зарегистрировать нового пользователя, а должно было получиться: %v", err)
		}
	})

	t.Run("Повторная регистрация", func(t *testing.T) {
		_, err := svc.RegisterUser(login, password)
		if err != domain.ErrUserExists {
			t.Fatal("Ожидалась ошибка из-за повторной регистрации", err)
		}
	})
}

// - LoginUser: успех, неверный пароль, несуществующий пользователь
func TestLoginUser(t *testing.T) {
	repo := store.New()
	svc := New(repo)
	login := "Keria"
	password := "1234567s"
	_, err := svc.RegisterUser(login, password)
	if err != nil {
		t.Fatalf("Не удалось зарегистрировать нового пользователя: %v", err)
	}
	t.Run("Успешный вход в систему", func(t *testing.T) {
		_, err = svc.LoginUser(login, password)
		if err != nil {
			t.Fatalf("Не удалось зайти в систему, а должно было получиться: %v", err)
		}
	})
	t.Run("Неверный пароль", func(t *testing.T) {
		_, err = svc.LoginUser(login, "1234")
		if err != domain.ErrInvalidPassword {
			t.Fatal("Должна была возникнуть ошибка из-за неверного пароля")
		}
	})
	t.Run("Несуществующий пользователь", func(t *testing.T) {
		_, err = svc.LoginUser("Sayana", password)
		if err != domain.ErrUserNotFound {
			t.Fatal("Должна была возникнуть ошибка из-за не зарегистрированного логина")
		}
	})
}

// - CreateOrder: успех, неверный номер Луна, повторная загрузка тем же пользователем, другим пользователем
func TestCreateOrder(t *testing.T) {
	repo := store.New()
	svc := New(repo)
	userID := 1
	number := "79927398713"

	t.Run("Успешное создание заказа", func(t *testing.T) {
		_, err := svc.CreateOrder(int64(userID), number)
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
		_, err := svc.CreateOrder(int64(userID), number)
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

// - Withdraw: успех, нехватка баллов, неверный номер Луна
func TestWithdraw(t *testing.T) {
	repo := store.New()
	svc := New(repo)
	userID := 1
	login := "Keria"
	password := "12345"
	cash := 120
	number := "79927398713"

	svc.RegisterUser(login, password)
	svc.TopUpBalance(int64(userID), float64(cash))

	t.Run("Успешное списание", func(t *testing.T) {
		err := svc.Withdraw(int64(userID), number, float64(60))
		if err != nil {
			t.Fatalf("Списание должно было быть успешным: %v", err)
		}
	})
	t.Run("Нехватка баллов на балансе", func(t *testing.T) {
		err := svc.Withdraw(int64(userID), number, float64(121))
		if err != domain.ErrInsufficientFunds {
			t.Fatal("Должна была возникнуть ошибка о нехватке средств")
		}
	})
	t.Run("Неверный номер Луна", func(t *testing.T) {
		err := svc.Withdraw(int64(userID), "123abc", float64(60))
		if err != domain.ErrInvalidOrder {
			t.Fatal("Должна была возникнуть ошибка о неверном номере заказа")
		}
	})
}
