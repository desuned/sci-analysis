.PHONY: run build build-prod vendor gen-doc

# Запуск приложения
run: build
	./$(BINARY_NAME)

# Сборка приложения с prod флагами
build:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=vendor -trimpath -ldflags="-s -w -X 'sci-analysis/internal/config.version=$(VERSION_NAME)'" -o $(BINARY_NAME) ./cmd/main.go

# Скачивание зависимостей
vendor:
	go mod vendor

# Генерация OpenAPI документации
gen-doc:
	swag init -d ./cmd,internal --outputTypes json -o internal/handler/swaggerui
