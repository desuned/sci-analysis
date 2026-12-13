package models

import (
	"net"
	"net/url"
	pkgslog "sci-analysis/pkg/slog"
)

type Config struct {
	// Version версия приложения, задаваемая флагами линкера при сборке проекта.
	Version string `json:"version" mapstructure:"version"`

	// ShutdownTimeoutSec максимальное время на завершение
	// всех процессов приложения при поступлении сигналов SIGINT или SIGTERM.
	ShutdownTimeoutSec int `json:"shutdown_timeout_sec" mapstructure:"shutdown_timeout_sec"`

	// Server структура настроек HTTP сервера.
	Server Server `json:"server" mapstructure:"server"`

	// Postgres структура настроек подключения к базам данных Postgres.
	Postgres Postgres `json:"postgres" mapstructure:"postgres"`

	// Logs структура настроек логгера.
	Logs []pkgslog.Log `json:"logs" mapstructure:"logs"`
}

// Server структура настроек HTTP сервера.
type Server struct {
	// Port порт на котором слушает HTTP сервер.
	Port string `json:"port" mapstructure:"port"`

	// ReadTimeoutSec таймаут чтения запроса в секундах.
	ReadTimeoutSec int `json:"read_timeout_sec" mapstructure:"read_timeout_sec"`

	// WriteTimeoutSec таймаут записи ответа в секундах.
	WriteTimeoutSec int `json:"write_timeout_sec" mapstructure:"write_timeout_sec"`
}

// Postgres структура настроек подключения к базам данных Postgres.
type Postgres struct {
	// Host адрес на котором поднят Postgres.
	Host string `json:"host" mapstructure:"host"`

	// Port порт на котором слушает Postgres.
	Port string `json:"port" mapstructure:"port"`

	// User пользователь под которым происходит подключение.
	User string `json:"user" mapstructure:"user"`

	// Password пароль с которым подключается пользователь User.
	Password string `json:"password" mapstructure:"password"`

	// DBName база данных подключения.
	DBName string `json:"db_name" mapstructure:"db_name"`

	// SSLMode режим SSL подключения к Postgres.
	SSLMode string `json:"ssl_mode" mapstructure:"ssl_mode"`

	// MaxConns максимальное количество соединений в пуле.
	MaxConns int `json:"max_conns" mapstructure:"max_conns"`

	// ConnectTimeoutSec таймаут установки соединения в секундах.
	ConnectTimeoutSec int `json:"connect_timeout_sec" mapstructure:"connect_timeout_sec"`
}

// DSN возвращает строку подключения к Postgres.
func (p Postgres) DSN() string {
	sslMode := p.SSLMode
	if sslMode == "" {
		sslMode = "disable"
	}

	u := &url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(p.User, p.Password),
		Host:     net.JoinHostPort(p.Host, p.Port),
		Path:     "/" + p.DBName,
		RawQuery: url.Values{"sslmode": []string{sslMode}}.Encode(),
	}

	return u.String()
}
