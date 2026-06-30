// Точка входа сервера. Реализуйте самостоятельно.
//
// Порядок инициализации:
//  1. Загрузить конфигурацию (пакет config)
//  2. Создать хранилище (пакет store)
//  3. Создать сервис (пакет service)
//  4. Запустить воркер начислений в горутине (svc.StartAccrualWorker)
//  5. Создать обработчик и роутер (пакеты handler, router)
//  6. Запустить HTTP-сервер
//  7. Реализовать graceful shutdown по сигналам SIGINT и SIGTERM
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gopherledger/internal/config"  // Предполагаем имя пакета
	"gopherledger/internal/handler" // Предполагаем имя пакета
	"gopherledger/internal/router"  // Предполагаем имя пакета
	"gopherledger/internal/service"
	"gopherledger/internal/store"
)

func main() {
	log.Println("Запуск сервера GopherLedger...")

	//  1. Загрузить конфигурацию (пакет config)
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Не удалось загрузить конфигурацию: %v", err)
	}

	//  2. Создать хранилище (пакет store)
	st := store.New()

	//  3. Создать сервис (пакет service)
	svc := service.New(st)

	//  4. Запустить воркер начислений в горутине (svc.StartAccrualWorker)
	workerCtx, cancelWorker := context.WithCancel(context.Background())
	defer cancelWorker()

	go func() {
		log.Println("Запуск воркера начислений...")
		svc.StartAccrualWorker(workerCtx)
	}()

	//  5. Создать обработчик и роутер (пакеты handler, router)
	h := handler.New(svc)
	r := router.New(cfg.LogLevel, h)

	//  6. Запустить HTTP-сервер
	serverAddr := fmt.Sprintf("%s:%d", cfg.Server, cfg.Port)

	server := &http.Server{
		Addr:    serverAddr,
		Handler: r,
	}

	// Канал для отслеживания ошибок запуска сервера
	serverErrors := make(chan error)

	// Запуск HTTP-сервер в отдельной горутине, чтобы он не блокировал main
	go func() {
		log.Printf("HTTP-сервер запущен на %s", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- fmt.Errorf("ошибка сервера: %w", err)
		}
	}()

	//  7. Реализовать graceful shutdown по сигналам SIGINT и SIGTERM
	shutdownSignals := make(chan os.Signal, 1)

	signal.Notify(shutdownSignals, syscall.SIGINT, syscall.SIGTERM)

	// Ловлю ошибки
	select {
	case err := <-serverErrors:
		log.Fatalf("Критическая ошибка при запуске: %v", err)

	case sig := <-shutdownSignals:
		log.Printf("Получен сигнал остановки (%s). Начинаем плавное завершение...", sig)

		log.Println("Остановка фонового воркера...")
		cancelWorker()

		// 15 секунд на то, чтобы завершить обработку текущих активных HTTP-запросов
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancelShutdown()

		log.Println("Остановка HTTP-сервера...")
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("Ошибка при принудительной остановке сервера: %v", err)
			// Если сервер не успел остановиться за 15 секунд, закрываю принудительно
			_ = server.Close()
		}
	}

	log.Println("Сервер успешно и плавно остановлен.")
}
