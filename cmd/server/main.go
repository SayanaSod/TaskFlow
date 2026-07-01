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
	"fmt"
	"gopherledger/internal/config"  // Предполагаем имя пакета
	"gopherledger/internal/handler" // Предполагаем имя пакета
	"gopherledger/internal/router"  // Предполагаем имя пакета
	"gopherledger/internal/service"
	"gopherledger/internal/store"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"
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

	//  7. Реализовать graceful shutdown по сигналам SIGINT и SIGTERM
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	log.Printf("Запускаем сервер на %s...", serverAddr)

	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Ошибка сервера: %v", err)
		}
	}()

	log.Println("Сервер запустился.")

	<-ctx.Done()
	log.Println("Получен сигнал отмены. Завершаем сервер...")

	cancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("Ошибка при плавной остановке сервера: %v", err)
	}
	log.Println("Сервер успешно и плавно остановлен.")
}
