package slog

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	fp "path/filepath"
)

// SetupLog возвращает логгер созданный в соответствии с переданной конфигурацией и версией приложения.
func SetupLog(logsCfg []Log, version string) (*slog.Logger, error) {
	// Инициализируем слайс длины количества целей логирования
	// для избежания дополнительных аллокаций.
	handlers := make([]slog.Handler, len(logsCfg))

	// Заполняем слайс обработчиков логов.
	for i, logCfg := range logsCfg {
		// Очищаем от мусора значений из конфигурации.
		logCfg = cleanValues(logCfg)

		// Получаем приёмник для записи лога.
		output, err := getOutput(logCfg)
		if err != nil {
			hdlErr := closeHandlers(handlers)
			return nil, fmt.Errorf("ошибка создания вывода логгера: %w", errors.Join(err, hdlErr))
		}

		// Получаем опции логгера.
		options, err := getOptions(logCfg)
		if err != nil {
			closeErr := output.Close()
			hdlErr := closeHandlers(handlers)
			return nil, fmt.Errorf("ошибка получения опций логгера: %w", errors.Join(err, closeErr, hdlErr))
		}

		// Добавляем обработчик логов в слайс.
		handlers[i] = NewHandler(output, options...)
	}

	// Создаём slog MultiHandler из всех обработчиков
	log := slog.New(NewMultiHandler(handlers...))

	// Добавляем ключ версии сборки ко всем логам.
	log = log.With(slog.String("version", version))

	return log, nil
}

// CloseLog вызывает метод Close() у обработчика, если он есть.
func CloseLog(log *slog.Logger) error {
	return closeHandler(log.Handler())
}

// ReopenLog вызывает метод Reopen() у обработчика, если он есть.
func ReopenLog(log *slog.Logger) error {
	return reopenHandler(log.Handler())
}

// getOptions возвращает опции логгера настроенные в соответствии с конфигурацией.
func getOptions(log Log) ([]Option, error) {
	level, err := getLevel(log)
	if err != nil {
		return nil, fmt.Errorf("ошибка получения уровня логирования: %w", err)
	}

	logType, err := getType(log)
	if err != nil {
		return nil, fmt.Errorf("ошибка получения типа сообщений логирования: %w", err)
	}

	options := append(make([]Option, 0, 6),
		WithLang(getLanguage(log)),
		WithTimeFormat(log.TimeFormat),
		WithLogLevel(level),
		WithLogType(logType),
	)

	if log.Caller {
		options = append(options, WithCaller())
	}

	if log.Color {
		options = append(options, WithColor())
	}

	return options, nil
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

// getOutput возвращает io.StringWriter соответствующий переданному log.Output.
func getOutput(log Log) (io.WriteCloser, error) {
	output := strings.ToLower(log.Output)

	switch {
	case output == "/dev/stdout", output == "stdout":
		return nopCloser{os.Stdout}, nil
	case strings.HasPrefix(output, "http://"):
		return nopCloser{NewHTTPWriter(log.Output, log.ServiceName, log.Level)}, nil
	default:
		err := os.MkdirAll(fp.Dir(log.Output), 0o755)
		if err != nil {
			return nil, fmt.Errorf("ошибка создания директории логов: %w", err)
		}
		return NewReopenWriter(log.Output)
	}
}

// getLanguage возвращает язык slog.Language соответствующий переданному log.Lang.
func getLanguage(log Log) Language {
	switch log.Lang {
	case "ru", "russian", "ру", "русский":
		return RussianLang
	default:
		return EnglishLang
	}
}

// getLevel возвращает уровень логирования slog.Level соответствующий переданному log.Level.
func getLevel(log Log) (slog.Level, error) {
	switch log.Level {
	case "debug", "-4":
		return slog.LevelDebug, nil
	case "info", "information", "0", "":
		return slog.LevelInfo, nil
	case "warn", "warning", "4":
		return slog.LevelWarn, nil
	case "err", "error", "8":
		return slog.LevelError, nil
	}

	return slog.LevelInfo, fmt.Errorf("неизвестный уровень логирования %q", log.Level)
}

// getType возвращает тип сообщения логирования соответствующий переданному log.Type.
func getType(log Log) (string, error) {
	switch log.Type {
	case "text", "текст", "обычный", "":
		return TextType, nil
	case "json", "джсон", "джейсон":
		return JSONType, nil
	}

	return "", fmt.Errorf("неизвестный тип сообщения логирования %q", log.Type)
}

// cleanValue очищает строку от возможного мусора.
func cleanValue(value string) string {
	return strings.TrimSpace(strings.ToLower(value))
}

// cleanValues очищает поля логгера от возможного мусора.
func cleanValues(logCfg Log) Log {
	if strings.TrimSpace(logCfg.Output) == "" {
		logCfg.Output = "/dev/stdout"
	}

	logCfg.Output = strings.TrimSpace(logCfg.Output)
	logCfg.Lang = cleanValue(logCfg.Lang)
	logCfg.Level = cleanValue(logCfg.Level)
	logCfg.Type = cleanValue(logCfg.Type)
	return logCfg
}

// closeHandler вызывает функцию закрытия хендлера Close(), если она есть.
func closeHandler(handler slog.Handler) error {
	if closer, ok := handler.(interface{ Close() error }); ok {
		return closer.Close()
	}
	return nil
}

// closeHandlers вызывает функции закрытия хендлеров Close(), если они есть.
func closeHandlers(handlers []slog.Handler) error {
	var errs []error
	for _, handler := range handlers {
		if err := closeHandler(handler); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// closeHandler вызывает функцию переоткрытия хендлера Reopen(), если она есть.
func reopenHandler(handler slog.Handler) error {
	if reopener, ok := handler.(interface{ Reopen() error }); ok {
		return reopener.Reopen()
	}
	return nil
}

// closeHandlers вызывает функции переоткрытия хендлеров Reopen(), если они есть.
func reopenHandlers(handlers []slog.Handler) error {
	var errs []error
	for _, handler := range handlers {
		if err := reopenHandler(handler); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
