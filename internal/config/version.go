package config

// version задаётся при сборке: -ldflags="-X 'sci-analysis/internal/config.version=...'".
var version string

// Version возвращает версию приложения, заданную при сборке.
func Version() string { return version }
