package slog

import (
	"context"
	"fmt"
	"log/slog"
)

func (h *Handler) colorFor(level slog.Level) string {
	format := "\033[%d;%dm"
	switch level {
	case slog.LevelDebug:
		return fmt.Sprintf(format, h.textColorDebug, h.bgColorDebug)
	case slog.LevelInfo:
		return fmt.Sprintf(format, h.textColorInfo, h.bgColorInfo)
	case slog.LevelWarn:
		return fmt.Sprintf(format, h.textColorWarn, h.bgColorWarn)
	case slog.LevelError:
		return fmt.Sprintf(format, h.textColorError, h.bgColorError)
	default:
		return fmt.Sprintf("\033[%dm", h.colorReset)
	}
}

func (h *Handler) handleText(ctx context.Context, r slog.Record) error {
	if err := h.text.Handle(ctx, r); err != nil {
		return err
	}

	// Цветной вывод
	if h.isColor {
		color := h.colorFor(r.Level)
		_, err := h.out.Write([]byte(color + h.buf.String() + h.colorFor(slog.Level(-999))))
		return err
	}

	// Обычный вывод
	_, err := h.out.Write(h.buf.Bytes())
	return err
}

func (h *Handler) handleJson(ctx context.Context, r slog.Record) error {
	if err := h.json.Handle(ctx, r); err != nil {
		return err
	}

	_, err := h.out.Write(h.buf.Bytes())
	return err
}

func (h *Handler) SetTextColor(level slog.Level, color Color) {
	switch level {
	case slog.LevelDebug:
		h.textColorDebug = color
	case slog.LevelInfo:
		h.textColorInfo = color
	case slog.LevelWarn:
		h.textColorWarn = color
	case slog.LevelError:
		h.textColorError = color
	}
}

func (h *Handler) SetBGColor(level slog.Level, color Color) {
	switch level {
	case slog.LevelDebug:
		h.bgColorDebug = color
	case slog.LevelInfo:
		h.bgColorInfo = color
	case slog.LevelWarn:
		h.bgColorWarn = color
	case slog.LevelError:
		h.bgColorError = color
	}
}
