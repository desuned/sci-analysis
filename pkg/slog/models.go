package slog

import "log/slog"

type (
	Color  int
	colors struct {
		colorReset     Color
		textColorError Color
		textColorInfo  Color
		textColorWarn  Color
		textColorDebug Color

		bgColorError Color
		bgColorInfo  Color
		bgColorWarn  Color
		bgColorDebug Color
	}

	Language string
	settings struct {
		timeFormat string
		lang       Language
		logLevel   slog.Level
		logType    string
		isCaller   bool
		isColor    bool
	}

	Option func(s *settings)

	// Log структура настроек логгера.
	Log struct {
		// Output место записи лога.
		Output string `json:"output" mapstructure:"output"`

		// Lang язык логирования.
		Lang string `json:"lang" mapstructure:"lang"`

		// TimeFormat шаблон формата времени лога.
		TimeFormat string `json:"time_format" mapstructure:"time_format"`

		// Level минимальный уровень лога который попадёт в вывод.
		Level string `json:"level" mapstructure:"level"`

		// Type тип лога (text/json).
		Type string `json:"type" mapstructure:"type"`

		// ServiceName название сервиса, пишущего лог.
		ServiceName string `json:"service_name" mapstructure:"service_name"`

		// Caller флаг необходимости добавить в лог ключ `caller`
		// с названием функции, вызвавшей срабатывание логера.
		Caller bool `json:"caller" mapstructure:"caller"`

		// Color флаг необходимости добавить в начало и конец лога
		// escape-коды для раскрашивания лога в соответствующий уровню цвет.
		Color bool `json:"color" mapstructure:"color"`
	}
)
