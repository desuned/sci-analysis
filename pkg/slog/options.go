package slog

import (
	"log/slog"
	"time"
)

// GetSlogHandlerOptions принимает неограниченное количество Option
// и возвращает соответствующий им *slog.HandlerOptions.
func GetSlogHandlerOptions(s settings) *slog.HandlerOptions {
	return &slog.HandlerOptions{
		Level: s.logLevel,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			// Не трогаем пользовательские вложенные параметры,
			// которые называются как системные.
			if len(groups) != 0 {
				return a
			}

			switch a.Key {
			case slog.TimeKey: // Преобразование времени к человеческому виду.
				t := a.Value.Time()
				a.Value = slog.StringValue(t.Format(s.timeFormat))
			case slog.LevelKey: // Перевод значений уровня логирования.
				if s.lang == RussianLang {
					switch a.Value.String() {
					case "DEBUG":
						a.Value = slog.StringValue("ОТЛАДКА")
					case "INFO":
						a.Value = slog.StringValue("ИНФО")
					case "WARN":
						a.Value = slog.StringValue("ПРЕДУПРЕЖДЕНИЕ")
					case "ERROR":
						a.Value = slog.StringValue("ОШИБКА")
					}
				}
			}
			return a
		},
	}
}

// WithLang устанавливает язык логгера. Доступные значения RussianLang и EnglishLang (по умолчанию).
func WithLang(lang Language) Option {
	return func(s *settings) {
		if lang == RussianLang {
			s.lang = RussianLang
		}
	}
}

// WithTimeFormat устанавливает формат вывода времени в логе. По умолчанию time.RFC3339.
func WithTimeFormat(format string) Option {
	return func(s *settings) {
		s.timeFormat = format
	}
}

// WithLogLevel устанавливает минимальный уровень показываемых логов. По умолчанию slog.LevelInfo.
func WithLogLevel(level slog.Level) Option {
	return func(s *settings) {
		s.logLevel = level
	}
}

// WithLogType устанавливает тип логирования JSONType или TextType (по умолчанию).
func WithLogType(logType string) Option {
	return func(s *settings) {
		if logType == JSONType {
			s.logType = JSONType
		} else {
			s.logType = TextType
		}
	}
}

// WithCaller добавляет в каждый лог поле caller внутри которого указывается:
// func - функция в которой был вызван логгер,
// file - файл в котором находится функция вызвавшая логгер,
// line - номер строки в файле, на которой находится вызов логгера.
func WithCaller() Option {
	return func(s *settings) {
		s.isCaller = true
	}
}

// WithColor включает цветной вывод логов
func WithColor() Option {
	return func(s *settings) {
		s.isColor = true
	}
}

// getDefaultSettings возвращает настройки по умолчанию.
func getDefaultSettings() settings {
	return settings{
		timeFormat: time.RFC3339,   // "2006-01-02T15:04:05Z07:00".
		lang:       EnglishLang,    // Английские названия уровня логов (DEBUG, INFO, WARN, ERROR).
		logLevel:   slog.LevelInfo, // Минимальный уровень логов - INFO.
		logType:    TextType,       // Тип логов - текстовый.
		isCaller:   false,          // Отключен вывод функции в которой был вызван логгер.
	}
}

// getDefaultColors возвращает цвета по умолчанию.
func getDefaultColors() colors {
	return colors{
		colorReset:     ColorReset,
		textColorError: TextColorRed,
		textColorInfo:  TextColorWhite,
		textColorWarn:  TextColorYellow,
		textColorDebug: TextColorGray,
		bgColorError:   BgColorReset,
		bgColorInfo:    BgColorReset,
		bgColorWarn:    BgColorReset,
		bgColorDebug:   BgColorReset,
	}
}
