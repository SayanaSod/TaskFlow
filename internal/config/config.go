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
	//ErrEmptyField   = errors.New("В конфигурационном файле не указан")
	ErrInvalidPort = errors.New("Порт должен быть в диапозоне 1-65535")
)

func (c *Config) FillDefaultsAndValidate() (*Config, error) {
	if c.Server == "" {
		c.Server = "local_host"
	}
	if c.Port == 0 {
		c.Port = 8080
	} else {
		if c.Port < 0 || c.Port > 65535 {
			return nil, ErrInvalidPort
		}
	}
	if c.LogLevel == "" {
		c.LogLevel = "info"
	}
	if c.Interval == 0 {
		c.Interval = 3
	}
	if c.Workers == 0 {
		c.Workers = 5
	}
	return c, nil
}

var DefaultConfig = Config{
	Server:   "localhost",
	Port:     8080,
	LogLevel: "info",
	Interval: 3,
	Workers:  5,
}

// Load читает конфигурацию из файла config.yaml.
// Если файл не найден или поле не задано, применяются значения по умолчанию.
func Load() (*Config, error) {
	file, err := os.Open("config.yaml")
	if err != nil {
		return &DefaultConfig, ErrConfNotFound
	}
	defer file.Close()
	cfg := &Config{}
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
	cfg, err = cfg.FillDefaultsAndValidate()
	if err != nil {
		return nil, err
	}
	return cfg, nil
}
