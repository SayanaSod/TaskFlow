// Пакет auth отвечает за генерацию и проверку токенов аутентификации.
// Токен - это случайная уникальная строка (например, UUID или hex-строка),
// которая однозначно связана с конкретным пользователем.
//
// Внутри пакета нужно хранить соответствие токен -> userID.
// Используйте для этого map с защитой от конкурентного доступа.
// Реализуйте этот пакет самостоятельно.
package auth

package auth

import (
	"errors"
	"fmt"
	"math/rand"
	"sync"
	"time"
)


// ErrInvalidToken возвращается, если токен не найден или недействителен.
var ErrInvalidToken = errors.New("недействительный токен")

// GenerateToken создаёт новый токен для пользователя с указанным ID
// и сохраняет связь токен -> userID внутри пакета.

type TokenInfo struct {
	UserID int64
	ExpiresAt time.Time
}

var (
	tokens   = make(map[string]TokenInfo) // Карта: токен -> TokenInfo
	tokensMu sync.RWMutex             
)

func GenerateToken(userID int64) (string, error) {
	tokensMu.Lock()
	defer tokensMu.Unlock()
	// Элемент случайности
	randomPart := rand.Uint64()
	token := fmt.Sprintf("%x.%x", userID, randomPart)
	tokens[token] = TokenInfo{UserID: userID, ExpiresAt: time.Now().Add(24*time.Hour)}
	
	return token, nil
}

// ValidateToken проверяет токен и возвращает ID пользователя.
// Возвращает ErrInvalidToken если токен не найден.
func ValidateToken(token string) (int64, error) {
	tokensMu.RLock()
	defer tokensMu.RUnlock()
	info, exists := tokens[token]
	if !exists {
		return 0, ErrInvalidToken
	}
	if time.Now().After(info.ExpiresAt) {
		// Я понимаю, что это не нужно было, но
		// мне казалось странным хранить вечный токен, поэтому 
		// я на прошлом этапе создала срок годности
		return 0, ErrInvalidToken
	}

	return info.UserID, nil
}