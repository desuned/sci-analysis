package slog

import (
	"context"
	"errors"
	"log/slog"
)

type MultiHandler struct {
	handlers []slog.Handler
}

// NewMultiHandler возвращает указатель на sMultiHandler.
func NewMultiHandler(handlers ...slog.Handler) *MultiHandler {
	innerHandlers := make([]slog.Handler, len(handlers))
	copy(innerHandlers, handlers)
	return &MultiHandler{
		handlers: innerHandlers,
	}
}

// Enabled возвращает истину, если хотя бы один из обработчиков включен
// для переданного уровня логирования.
func (h *MultiHandler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, handler := range h.handlers {
		if handler.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

// Handle рассылает запись во все включенные обработчики.
func (h *MultiHandler) Handle(ctx context.Context, r slog.Record) error {
	var errs []error

	for _, handler := range h.handlers {
		clonedRecord := r.Clone()
		if !handler.Enabled(ctx, clonedRecord.Level) {
			continue
		}
		if err := handler.Handle(ctx, clonedRecord); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// WithAttrs добавляет атрибуты ко всем обработчикам.
func (h *MultiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	handlersWithAttrs := make([]slog.Handler, len(h.handlers))
	for i, handler := range h.handlers {
		handlersWithAttrs[i] = handler.WithAttrs(attrs)
	}
	return &MultiHandler{handlers: handlersWithAttrs}
}

// WithGroup добавляет группу ко всем обработчикам
// в которую далее буду добавляться все атрибуты.
func (h *MultiHandler) WithGroup(name string) slog.Handler {
	handlersWithGroup := make([]slog.Handler, len(h.handlers))
	for i, handler := range h.handlers {
		handlersWithGroup[i] = handler.WithGroup(name)
	}
	return &MultiHandler{handlers: handlersWithGroup}
}

// Close закрывает все обработчики, поддерживающие Close() error.
func (h *MultiHandler) Close() error {
	var errs []error

	for _, handler := range h.handlers {
		if closer, ok := handler.(interface{ Close() error }); ok {
			if err := closer.Close(); err != nil {
				errs = append(errs, err)
			}
		}
	}

	return errors.Join(errs...)
}

// Reopen переоткрывает обработчики логов, поддерживающие Reopen() error.
func (h *MultiHandler) Reopen() error {
	var errs []error

	for _, handler := range h.handlers {
		if reopener, ok := handler.(interface{ Reopen() error }); ok {
			if err := reopener.Reopen(); err != nil {
				errs = append(errs, err)
			}
		}
	}

	return errors.Join(errs...)
}
