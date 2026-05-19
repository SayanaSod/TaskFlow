// Пакет config загружает конфигурацию приложения из YAML-файла.
// Реализуйте этот пакет самостоятельно.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config содержит параметры запуска сервера.
// Изучите config.yaml и добавьте поля самостоятельно.
type Config struct {
	Server   string
	Port     int
	LogLevel string
	Interval int
	Workers  int
}

var (
	ErrConfNotFound = errors.New("Файл config.yaml не найден")
	ErrEmptyField   = errors.New("В конфигурационном файле не указан")
	ErrInvalidPort  = errors.New("Порт должен быть в диапозоне 1-65535")
)

func (c *Config) Validate() []error {
	var errors []error
	if c.Server == "" {
		errors = append(errors, fmt.Errorf("%w server_host", ErrEmptyField))
	}
	if c.Port == 0 {
		errors = append(errors, fmt.Errorf("%w server_port", ErrEmptyField))
	} else {
		if c.Port < 0 || c.Port > 65535 {
			errors = append(errors, ErrInvalidPort)
		}
	}
	if c.LogLevel == "" {
		errors = append(errors, fmt.Errorf("%w log_level", ErrEmptyField))
	}
	if c.Interval == 0 {
		errors = append(errors, fmt.Errorf("%w accrual_interval_seconds", ErrEmptyField))
	}
	if c.Workers == 0 {
		errors = append(errors, fmt.Errorf("%w worker_concurrency", ErrEmptyField))
	}
	return errors
}

// Load читает конфигурацию из файла config.yaml.
// Если файл не найден или поле не задано, применяются значения по умолчанию.
func Load() (*Config, error) {
	file, err := os.Open("config.yaml")
	if err != nil {
		return nil, ErrConfNotFound
	}
	defer file.Close()
	cfg := Config{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		key := strings.TrimSpace(parts[0])
		value := strings.Trim(parts[1], " \"")
		switch key {
		case "server_host":
			cfg.Server = value
		case "server_port":
			cfg.Port, _ = strconv.Atoi(value)
		case "log_level":
			cfg.LogLevel = value
		case "accrual_interval_seconds":
			cfg.Interval, _ = strconv.Atoi(value)
		case "worker_concurrency":
			cfg.Workers, _ = strconv.Atoi(value)
		}
		if err := scanner.Err(); err != nil {
			return nil, fmt.Errorf("Произошла ошибка на этапе чтения файла config.yaml: %w", err)
		}
	}
	errs := cfg.Validate()
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return &cfg, nil
}
