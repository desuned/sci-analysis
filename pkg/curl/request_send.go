package curl

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

// SendRequest отправляет запрос и возвращает *http.Response и ошибку.
//
// ВАЖНО: НЕ ЗАБЫВАЙТЕ ПОСЛЕ ПОЛУЧЕНИЯ ЗАКРЫВАТЬ resp.Body.
func SendRequest(ctx context.Context, r *Request) (*http.Response, error) {
	// Валидируем параметры запроса.
	if err := validateRequest(r); err != nil {
		return nil, fmt.Errorf("ошибка валидации параметров запроса: %w", err)
	}

	// Для не заданных параметров устанавливаем значения по умолчанию.
	setDefaultParams(r)

	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: r.InsecureSkipVerify, //nolint:gosec // G402: управляется полем InsecureSkipVerify
			},
			DialContext:           r.DialContext,
			ResponseHeaderTimeout: *r.ResponseHeaderTimeout,
			IdleConnTimeout:       *r.IdleConnTimeout,
			DisableCompression:    r.DisableCompression,
		},
	}

	// Создаём запрос.
	req, errRequest := http.NewRequestWithContext(ctx, *r.Method, *r.URL, bytes.NewBuffer(r.Body))
	if errRequest != nil {
		return nil, errRequest
	}

	// Устанавливаем заданные заголовки запроса.

	req.Header.Set(ContentType, *r.ContentType)

	if r.Referer != nil {
		req.Header.Set(REFERER, *r.Referer)
	}

	if r.Token != nil {
		req.Header.Set(AuthorizationHeader, *r.Token)
	}

	if r.Cookie != nil {
		req.Header.Set(Cookie, *r.Cookie)
	}

	if r.RequestID != nil {
		req.Header.Set(XRequestID, *r.RequestID)
	}

	if r.BasicAuth != nil {
		req.SetBasicAuth(r.BasicAuth.User, r.BasicAuth.Password)
	}

	// Выполняем запрос.
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}

	// Возвращаем ответ с открытым телом,
	// для возможности передачи (проксирования) файла
	// без его сохранения в сервисе.
	// Не забывайте закрывать resp.Body.
	return resp, nil
}

// validateRequest проверяет параметры запроса на корректность
// и возвращает форматированную ошибку при их некорректности.
func validateRequest(r *Request) error {
	e := errors.New

	switch {
	case r == nil:
		return e("не заданы параметры запроса")
	case r.Method == nil:
		return e("не задан метод запроса")
	case r.URL == nil:
		return e("не задан адрес запроса")
	case r.ContentType == nil:
		return e("не задан тип содержимого запроса")
	default:
		return nil
	}
}

// setDefaultParams устанавливает параметры запроса по умолчанию.
//   - ResponseHeaderTimeout: 30s
//   - IdleConnTimeout: 90s
//   - DialContext.Timeout: 5s
//   - DialContext.KeepAlive: 30s
func setDefaultParams(r *Request) {
	if r.ResponseHeaderTimeout == nil {
		r.ResponseHeaderTimeout = new(30 * time.Second)
	}

	if r.IdleConnTimeout == nil {
		r.IdleConnTimeout = new(90 * time.Second)
	}

	if r.DialContext == nil {
		r.DialContext = (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext
	}
}
