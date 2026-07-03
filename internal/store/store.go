// Package store Пакет store реализует хранилище данных в памяти.
// Используйте отдельные мьютексы для независимых групп данных.
// Реализуйте этот пакет самостоятельно.
package store

import (
	"fmt"
	"gopherledger/internal/domain"
	"slices"
	"sync"
	"time"
)

// Store хранит все данные приложения в памяти.
// Добавьте средства защиты конкурентного доступа самостоятельно.
type Store struct {
	usersMu sync.RWMutex
	// users хранит пользователей по их ID
	users map[int64]*domain.User
	// usersByLogin хранит пользователей по логину - для быстрого поиска при авторизации
	usersByLogin map[string]*domain.User

	ordersMu sync.RWMutex
	// orders хранит заказы по номеру заказа
	orders map[string]*domain.Order

	cashMu sync.RWMutex
	// balances хранит текущий баланс каждого пользователя по его ID
	balances map[int64]*domain.Balance
	// withdrawals хранит историю списаний для каждого пользователя по его ID
	withdrawals map[int64][]*domain.Withdrawal

	// nextID используется для генерации уникальных числовых ID
	nextID int64
}

// New создаёт и возвращает новое пустое хранилище.
func New() *Store {
	return &Store{
		users:        make(map[int64]*domain.User),
		usersByLogin: make(map[string]*domain.User),
		orders:       make(map[string]*domain.Order),
		balances:     make(map[int64]*domain.Balance),
		withdrawals:  make(map[int64][]*domain.Withdrawal),
	}
}

// CreateUser добавляет нового пользователя.
// Возвращает domain.ErrUserExists если логин уже занят.
func (s *Store) CreateUser(login, passwordHash string) (*domain.User, error) {
	s.usersMu.Lock()
	defer s.usersMu.Unlock()
	if _, exists := s.usersByLogin[login]; exists {
		return nil, domain.ErrUserExists
	}
	s.nextID++
	user := &domain.User{
		ID:           s.nextID,
		Login:        login,
		PasswordHash: passwordHash,
	}
	s.usersByLogin[login] = user
	s.balances[user.ID] = &domain.Balance{
		Current:   0,
		Withdrawn: 0,
	}
	return user, nil
}

// GetUserByLogin возвращает пользователя по логину.
// Возвращает domain.ErrUserNotFound если пользователь не найден.
func (s *Store) GetUserByLogin(login string) (*domain.User, error) {
	s.usersMu.RLock()
	defer s.usersMu.RUnlock()
	user, exists := s.usersByLogin[login]
	if !exists {
		return nil, domain.ErrUserNotFound
	}
	return user, nil
}

// CreateOrder добавляет новый заказ для пользователя.
// Возвращает domain.ErrOrderOwnedByUser если этот пользователь уже загружал этот номер.
// Возвращает domain.ErrOrderExists если номер принадлежит другому пользователю.
func (s *Store) CreateOrder(userID int64, number string) (*domain.Order, error) {
	s.ordersMu.Lock()
	defer s.ordersMu.Unlock()
	order, exists := s.orders[number]
	if exists {
		if order.UserID == userID {
			return nil, domain.ErrOrderOwnedByUser
		}
		return nil, domain.ErrOrderExists
	}
	s.nextID++
	order = &domain.Order{
		ID:         s.nextID,
		UserID:     userID,
		Number:     number,
		Status:     "NEW",
		UploadedAt: time.Now().UTC().Truncate(time.Second),
	}
	s.orders[number] = order
	return order, nil
}

// GetUserOrders возвращает все заказы пользователя, сначала новые.
// Возвращаю пустой срез при нуле заказов
func (s *Store) GetUserOrders(userID int64) ([]domain.OrderForList, error) {
	s.ordersMu.RLock()
	defer s.ordersMu.RUnlock()
	result := make([]domain.OrderForList, 0)
	for _, order := range s.orders {
		if order.UserID == userID {
			res := domain.OrderForList{
				Number:      order.Number,
				Status:      order.Status,
				Accrual:     order.Accrual,
				Uploaded_at: order.UploadedAt,
			}
			result = append(result, res)
		}
	}
	slices.SortFunc(result, func(a, b domain.OrderForList) int {
		return b.Uploaded_at.Compare(a.Uploaded_at)
	})

	return result, nil
}

// GetOrdersForProcessing возвращает все заказы в статусе NEW или PROCESSING.
// Возвращаю пустой срез при нуле заказов
func (s *Store) GetOrdersForProcessing() ([]domain.Order, error) {
	s.ordersMu.RLock()
	defer s.ordersMu.RUnlock()
	result := make([]domain.Order, 0)
	for _, order := range s.orders {
		if order.Status == "NEW" || order.Status == domain.OrderStatusProcessing {
			result = append(result, *order)
		}
	}
	return result, nil
}

// UpdateOrderStatus обновляет статус и начисление заказа.
// Если статус PROCESSED и accrual > 0, баланс пользователя пополняется.
func (s *Store) UpdateOrderStatus(number, status string, accrual float64) error {
	s.ordersMu.Lock()
	defer s.ordersMu.Unlock()
	order, exists := s.orders[number]
	if !exists {
		return domain.ErrInvalidOrder
	}
	order.Status = status
	if status == domain.OrderStatusProcessed && accrual > 0 {
		order.Accrual = accrual
		balance, exists := s.balances[order.UserID]
		if !exists {
			return domain.ErrUserNotFound
		}
		balance.Current += accrual
	}
	return nil
}

// TopUpBalance пополняет баланс пользователя
func (s *Store) TopUpBalance(userID int64, cash float64) error {
	s.cashMu.Lock()
	defer s.cashMu.Unlock()
	balance, exists := s.balances[userID]
	if !exists {
		return fmt.Errorf("баланс не может быть пополнен, т.к. %w", domain.ErrUserNotFound)
	}
	balance.Current += cash
	return nil
}

// GetBalance возвращает баланс пользователя.
func (s *Store) GetBalance(userID int64) (*domain.Balance, error) {
	s.cashMu.RLock()
	defer s.cashMu.RUnlock()
	balance, exists := s.balances[userID]
	if !exists {
		return balance, fmt.Errorf("баланс не найден, т.к. %w", domain.ErrUserNotFound)
	}
	return balance, nil
}

// Withdraw списывает сумму с баланса и записывает операцию.
// Возвращает domain.ErrInsufficientFunds если баланса не хватает.
// Обе операции должны быть атомарны: либо обе успешны, либо ни одна.
func (s *Store) Withdraw(userID int64, orderNumber string, sum float64) error {
	s.cashMu.Lock()
	defer s.cashMu.Unlock()
	balance, exists := s.balances[userID]
	if !exists {
		return domain.ErrUserNotFound
	}
	if balance.Current < sum {
		return domain.ErrInsufficientFunds
	}
	balance.Current -= sum
	balance.Withdrawn += sum
	s.nextID++
	withdrawal := &domain.Withdrawal{
		ID:          s.nextID,
		UserID:      userID,
		OrderNumber: orderNumber,
		Sum:         sum,
		ProcessedAt: time.Now().UTC().Truncate(time.Second),
	}
	s.withdrawals[userID] = append(s.withdrawals[userID], withdrawal)
	return nil
}

// GetWithdrawals возвращает историю списаний пользователя, сначала новые.
// Если ничего не нашлось, возвращается пустой срез
func (s *Store) GetWithdrawals(userID int64) ([]domain.WithdrawalForList, error) {
	s.cashMu.RLock()
	defer s.cashMu.RUnlock()
	withdrawals := s.withdrawals[userID]
	result := make([]domain.WithdrawalForList, 0)
	for _, withdrawal := range withdrawals {
		res := domain.WithdrawalForList{
			Order:        withdrawal.OrderNumber,
			Sum:          withdrawal.Sum,
			Processed_at: withdrawal.ProcessedAt,
		}
		result = append(result, res)
	}
	if len(withdrawals) == 0 {
		return result, nil
	}
	slices.SortFunc(result, func(a, b domain.WithdrawalForList) int {
		return b.Processed_at.Compare(a.Processed_at)
	})

	return result, nil
}

// GetSystemStats Для Статистики в хэндлере
func (s *Store) GetSystemStats() *domain.SystemStats {
	s.usersMu.RLock()
	s.ordersMu.RLock()
	stats := &domain.SystemStats{
		TotalUsers:     len(s.usersByLogin),
		TotalOrders:    len(s.orders),
		OrdersByStatus: make(map[string]int),
	}
	s.usersMu.RUnlock()

	for _, order := range s.orders {
		stats.OrdersByStatus[order.Status]++
		if order.Accrual != 0 {
			stats.TotalAccrual += order.Accrual
		}
	}
	s.ordersMu.RUnlock()

	s.cashMu.RLock()
	for _, balance := range s.balances {
		stats.TotalWithdrawn += balance.Withdrawn
	}
	s.cashMu.RUnlock()
	return stats
}
