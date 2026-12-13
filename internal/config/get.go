package config

import (
	"fmt"
	"strings"

	"sci-analysis/internal/models"

	"github.com/spf13/viper"
)

// GetConfig возвращает указатель на конфигурацию и ошибку.
func GetConfig() (*models.Config, error) {
	// Задаём путь конфига.
	viper.AddConfigPath("configs")
	viper.SetConfigName(".config")
	viper.SetConfigType("json")

	// Читаем конфиг.
	if err := viper.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("ошибка чтения файла конфигурации: %w", err)
	}

	// Читаем переменные окружения.
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.AutomaticEnv()

	// Десериализуем конфиг в структуру.
	var cfg models.Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("не удалось десериализовать конфигурацию в структуру: %w", err)
	}

	// Заполняем поле версии.
	cfg.Version = Version()

	return &cfg, nil
}
