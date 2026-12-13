.PHONY: test test-v test-race test-data-get test-data-up test-data-down cover cover.out cover-html mocks mocks-clean

# Запуск тестов
test:
	go test ./...

# Запуск тестов в verbose режиме
test-v:
	go test -v ./...

# Запуск тестов с детектором гонок
test-race:
	go test -race ./...

# Создание файла покрытия coverage.html
cover: cover.out
	go tool cover -html=cover.out -o coverage.html

# Профиль покрытия от go test
cover.out:
	go test -coverprofile=cover.out ./...

# Открытие покрытия в браузере
# Файл открывается из репозитория, а не из /tmp: браузеры-снапы (например,
# Firefox из snap) не видят временную директорию go tool cover.
cover-html: cover
	xdg-open coverage.html
