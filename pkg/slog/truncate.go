package slog

import (
	"log/slog"
	"unicode/utf8"
)

// TruncateString является аналогом slog.String() с обрезкой строки value до n символов.
// Если строка value содержит более n символов (рун), то она будет обрезана до n рун
// и в её конец будет добавлено многоточие. Обрезка выполняется по рунам, поэтому
// многобайтовые символы не разбиваются на части. Отрицательное значение n трактуется как 0.
func TruncateString(key, value string, n int) slog.Attr {
	if n < 0 {
		n = 0
	}
	if utf8.RuneCountInString(value) > n {
		runes := []rune(value)
		value = string(runes[:n]) + "..."
	}
	return slog.String(key, value)
}

// TruncateArray является аналогом slog.Any() с обрезкой массива value до n элементов.
// Если массив value содержит более n элементов, то он будет обрезан до n элементов.
// Отрицательное значение n трактуется как 0.
func TruncateArray[T any](key string, value []T, n int) slog.Attr {
	if n < 0 {
		n = 0
	}
	if len(value) > n {
		value = value[:n]
	}
	return slog.Any(key, value)
}
