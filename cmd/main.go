package main

import (
	"fmt"

	"sci-analysis/internal/config"
	pkgslog "sci-analysis/pkg/slog"

	defaultLog "log"
)

// @title sci-analysis
// @version 0.0.1
// @description Документация для sci-analysis
// @BasePath /api/v1/sci-analysis
func main() {
	if err := run(); err != nil {
		defaultLog.Fatalf("ошибка запуска приложения: %s", err.Error())
	}
}

func run() error {
	cfg, err := config.GetConfig()
	if err != nil {
		return fmt.Errorf("не удалось прочитать конфигурацию: %w", err)
	}

	log, err := pkgslog.SetupLog(cfg.Logs, cfg.Version)
	if err != nil {
		return fmt.Errorf("не удалось настроить логгер: %w", err)
	}
	defer func() {
		if closeErr := pkgslog.CloseLog(log); closeErr != nil {
			defaultLog.Printf("не удалось закрыть логгер: %s", closeErr.Error())
		}
	}()

	log.Warn("warning")
	log.Error("error")

	return nil
}
