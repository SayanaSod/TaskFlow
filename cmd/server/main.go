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
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gopherledger/internal/config"
	"gopherledger/internal/handler"
	"gopherledger/internal/router"
	"gopherledger/internal/service"
	"gopherledger/internal/store"
)

func main() {
	// 1. Загрузить конфигурацию (пакет config)
	cfg := config.Load()
	// 2. Создать хранилище (пакет store)
	repo := store.New()
	// 3. Создать сервис (пакет service)
	svc := service.New(repo)
	// 4. Запустить воркер начислений в горутине (svc.StartAccrualWorker)
	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()
	
	go func() {
		log.Println("Запуск воркера начислений...")
		svc.StartAccrualWorker(workerCtx)
	}()

	// 5. Создать обработчик и роутер (пакеты handler, router)
	h := handler.New(svc)
	r := router.New(h)

	// 6. Запустить HTTP-сервер
	srv := &http.Server{
		Addr:         cfg.RunAddr,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("Запуск сервера на %s", cfg.RunAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Ошибка сервера: %v", err)
		}
	}()

	// 7. Реализовать graceful shutdown по сигналам SIGINT и SIGTERM
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	<-stop
	log.Println("Получен сигнал остановки, завершаем работу...")

	workerCancel()

	// Даю серверу время, чтобы завершить текущие запросы
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("Ошибка при принудительной остановке сервера: %v", err)
	}

	log.Println("Сервер успешно остановлен.")
}
