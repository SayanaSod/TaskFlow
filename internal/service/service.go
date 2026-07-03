// Package service Пакет service содержит бизнес-логику приложения.
//
// Взаимодействие с хранилищем осуществляется через интерфейс.
// Определите этот интерфейс здесь, по месту использования.
package service

import (
	"context"
	"crypto/sha256"
	"fmt"
	"gopherledger/internal/auth"
	"gopherledger/internal/domain"
	"log"
	"math/rand"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"
)

// Repository Service реализует бизнес-логику приложения.
// Замените поле repo в структуре на свой интерфейс.
//
// processingOrders хранит номера заказов, которые сейчас обрабатываются воркером.
// Защитите конкурентный доступ к этому полю самостоятельно.
type Repository interface {
	CreateUser(login, passwordHash string) (*domain.User, error)
	GetUserByLogin(login string) (*domain.User, error)
	GetUserOrders(userID int64) ([]domain.OrderForList, error)
	TopUpBalance(userID int64, cash float64) error
	GetBalance(userID int64) (*domain.Balance, error)
	CreateOrder(userID int64, number string) (*domain.Order, error)
	Withdraw(userID int64, orderNumber string, sum float64) error
	GetWithdrawals(userID int64) ([]domain.WithdrawalForList, error)
	GetOrdersForProcessing() ([]domain.Order, error)
	UpdateOrderStatus(number, status string, accrual float64) error
	GetSystemStats() *domain.SystemStats
}

type Service struct {
	repo             Repository // замените на свой интерфейс в структуре
	mu               sync.Mutex
	processingOrders map[string]bool
}

// New создаёт Service.
func New(repo Repository) *Service {
	return &Service{
		repo:             repo,
		processingOrders: make(map[string]bool),
	}
}

// ---------------------------------------------------------------------------
// Методы бизнес-логики - реализуйте самостоятельно
// ---------------------------------------------------------------------------

// HashPassword RegisterUser регистрирует нового пользователя и возвращает токен аутентификации.
// Хешируйте пароль перед сохранением с помощью crypto/sha256.
func HashPassword(password string) string {
	h := sha256.New()
	h.Write([]byte(password))
	return fmt.Sprintf("%x", h.Sum(nil))
}

func (s *Service) RegisterUser(login, password string) (string, error) {
	if login == "" || password == "" {
		return "", domain.ErrEmptyUser
	}
	passwordHash := HashPassword(password)
	user, err := s.repo.CreateUser(login, passwordHash)
	if err != nil {
		return "", err
	}
	token, err := auth.GenerateToken(user.ID)
	return token, err
}

// LoginUser проверяет учётные данные и возвращает токен аутентификации.
func (s *Service) LoginUser(login, password string) (string, error) {
	user, err := s.repo.GetUserByLogin(login)
	if err != nil {
		return "", err
	}
	if user.PasswordHash == HashPassword(password) {
		token, err := auth.GenerateToken(user.ID)
		return token, err
	}
	return "", domain.ErrInvalidPassword
}

// CreateOrder проверяет номер заказа по алгоритму Луна и сохраняет заказ.
func (s *Service) CreateOrder(userID int64, number string) (*domain.Order, error) {
	valid := validateLuhn(number)
	if !valid {
		return nil, domain.ErrInvalidOrder
	}
	order, err := s.repo.CreateOrder(userID, number)
	return order, err
}

// GetUserOrders возвращает все заказы пользователя.
func (s *Service) GetUserOrders(userID int64) ([]domain.OrderForList, error) {
	result, err := s.repo.GetUserOrders(userID)
	return result, err
}

func (s *Service) TopUpBalance(userID int64, cash float64) error {
	err := s.repo.TopUpBalance(userID, cash)
	return err
}

// GetBalance возвращает текущий баланс пользователя.
func (s *Service) GetBalance(userID int64) (domain.Balance, error) {
	result, err := s.repo.GetBalance(userID)
	if err != nil {
		return domain.Balance{}, err
	}
	return *result, err
}

// Withdraw проверяет номер заказа по алгоритму Луна и списывает сумму с баланса.
func (s *Service) Withdraw(userID int64, number string, sum float64) error {
	valid := validateLuhn(number)
	if !valid {
		return domain.ErrInvalidOrder
	}
	err := s.repo.Withdraw(userID, number, sum)
	return err
}

// GetWithdrawals возвращает историю списаний пользователя.
func (s *Service) GetWithdrawals(userID int64) ([]domain.WithdrawalForList, error) {
	withdrawals, err := s.repo.GetWithdrawals(userID)
	return withdrawals, err
}

// GetSystemStats Для статистики в хэндлере
func (s *Service) GetSystemStats() *domain.SystemStats {
	return s.repo.GetSystemStats()
}

// validateLuhn проверяет контрольную сумму номера заказа по алгоритму Луна.
// Вызывается при загрузке заказа и при списании баллов.
func validateLuhn(number string) bool {
	var sum int
	parity := len(number) % 2

	for i, r := range number {
		if r < '0' || r > '9' {
			return false
		}

		digit := int(r - '0')
		if i%2 == parity {
			digit *= 2
			if digit > 9 {
				digit -= 9
			}
		}
		sum += digit
	}

	return sum%10 == 0
}

// ---------------------------------------------------------------------------
// Воркер начислений
//
// StartAccrualWorker предоставлен. Реализуйте processAllPendingOrders
// и processOrder самостоятельно.
//
// Это самая интересная часть проекта: конкурентная обработка заказов.
// Подумайте, как защитить доступ к processingOrders из нескольких горутин.
// ---------------------------------------------------------------------------

// StartAccrualWorker запускает фоновый цикл, который каждые 3 секунды
// передаёт необработанные заказы в processAllPendingOrders.
// Останавливается при отмене ctx.
func (s *Service) StartAccrualWorker(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.processAllPendingOrders(ctx)
		}
	}
}

// processAllPendingOrders получает заказы для обработки и запускает горутины.
// Реализуйте самостоятельно.
func (s *Service) processAllPendingOrders(ctx context.Context) {
	// TODO: замените interface{} на свой интерфейс и раскомментируйте
	orders, err := s.repo.GetOrdersForProcessing()
	if err != nil {
		log.Printf("Воркер: не удалось получить заказы: %v", err)
		return
	}
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(5)

	// TODO: итерируйтесь по заказам, пропускайте те что уже в обработке,
	// для остальных запускайте s.processOrder через g.Go

	for _, order := range orders {
		orderNumber := order.Number
		s.mu.Lock()
		if s.processingOrders[orderNumber] {
			s.mu.Unlock()
			continue
		}
		s.processingOrders[orderNumber] = true
		s.mu.Unlock()
		g.Go(func() error {
			defer func() {
				s.mu.Lock()
				delete(s.processingOrders, orderNumber)
				s.mu.Unlock()
			}()

			s.processOrder(gctx, orderNumber)
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		log.Printf("воркер: ошибка группы: %v", err)
	}
}

// processOrder обрабатывает один заказ. Реализуйте самостоятельно.
// Используйте вспомогательные функции ниже для генерации случайных значений.
func (s *Service) processOrder(ctx context.Context, number string) {
	select {
	case <-time.After(randomDelay()):
	case <-ctx.Done():
		return
	}

	status := domain.OrderStatusProcessed
	accrual := randomAccrual()

	if isInvalid() {
		status = domain.OrderStatusInvalid
		accrual = 0
	}

	err := s.repo.UpdateOrderStatus(number, status, accrual)
	if err != nil {
		log.Printf("Воркер: ошибка обновления заказа %s: %v", number, err)
	}
}

// ---------------------------------------------------------------------------
// Вспомогательные функции - предоставлены
// ---------------------------------------------------------------------------

// randomAccrual возвращает случайное начисление от 10 до 500 баллов.
func randomAccrual() float64 {
	return float64(rand.Intn(491) + 10)
}

// randomDelay возвращает случайную задержку от 2 до 6 секунд.
func randomDelay() time.Duration {
	return time.Duration(rand.Intn(5)+2) * time.Second
}

// isInvalid возвращает true примерно в 10% случаев.
func isInvalid() bool {
	return rand.Intn(10) == 0
}
