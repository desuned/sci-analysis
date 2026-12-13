package slog

import (
	"bytes"
	"context"
	"io"
	"log"
	"log/slog"
	"runtime"
	"sync"
)

type Handler struct {
	out  io.WriteCloser
	buf  *bytes.Buffer
	mu   *sync.Mutex
	text *slog.TextHandler
	json *slog.JSONHandler
	colors
	settings
}

// NewHandler возвращает указатель на MultiHandler.
func NewHandler(out io.WriteCloser, opts ...Option) *Handler {
	// Получаем настройки по умолчанию
	s := getDefaultSettings()

	// Применяем преданный опции
	for _, opt := range opts {
		opt(&s)
	}

	// Формируем опции для slog
	slogOpts := GetSlogHandlerOptions(s)

	buf := &bytes.Buffer{}
	return &Handler{
		out:      out,
		buf:      buf,
		mu:       &sync.Mutex{},
		text:     slog.NewTextHandler(buf, slogOpts),
		json:     slog.NewJSONHandler(buf, slogOpts),
		colors:   getDefaultColors(),
		settings: s,
	}
}

// Enabled возвращает истину, если обработчик включен
// для переданного уровня логирования.
func (h *Handler) Enabled(ctx context.Context, level slog.Level) bool {
	switch h.settings.logType {
	case JSONType:
		return h.json.Enabled(ctx, level)
	case TextType:
		return h.text.Enabled(ctx, level)
	}

	return false
}

// Handle форматирует запись и передаёт её для вывода.
func (h *Handler) Handle(ctx context.Context, r slog.Record) error {
	if h.isCaller && r.PC != 0 {
		fs := runtime.CallersFrames([]uintptr{r.PC})
		f, _ := fs.Next()
		r.AddAttrs(slog.Group("caller",
			slog.String("func", f.Function),
			slog.String("file", f.File),
			slog.Int("line", f.Line),
		))
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	h.buf.Reset()

	var err error
	switch h.settings.logType {
	case TextType:
		err = h.handleText(ctx, r)
	case JSONType:
		err = h.handleJson(ctx, r)
	}

	if err != nil {
		log.Printf("Ошибка записи лога: %s", err.Error())
	}

	return err
}

// WithAttrs возвращает новый объект slog.Handler, добавляя переданные атрибуты в конец.
func (h *Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &Handler{
		out:      h.out,
		buf:      h.buf,
		mu:       h.mu,
		text:     h.text.WithAttrs(attrs).(*slog.TextHandler),
		json:     h.json.WithAttrs(attrs).(*slog.JSONHandler),
		colors:   h.colors,
		settings: h.settings,
	}
}

// WithGroup добавляет группу к обработчику
// в которую далее буду добавляться все атрибуты.
func (h *Handler) WithGroup(name string) slog.Handler {
	return &Handler{
		out:      h.out,
		buf:      h.buf,
		mu:       h.mu,
		text:     h.text.WithGroup(name).(*slog.TextHandler),
		json:     h.json.WithGroup(name).(*slog.JSONHandler),
		colors:   h.colors,
		settings: h.settings,
	}
}

// Close закрывает приёмник логирования.
func (h *Handler) Close() error {
	return h.out.Close()
}

// Reopen переоткрывает приёмник логирования.
func (h *Handler) Reopen() error {
	if reopener, ok := h.out.(interface{ Reopen() error }); ok {
		return reopener.Reopen()
	}
	return nil
}
