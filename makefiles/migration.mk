.PHONY: migration-create migration-local-up migration-local-down

# Создание миграций для базы Postgres
migration-create:
	migrate create -ext sql -dir migrations/ -seq $(NAME_MIGRATE)

# $(1) – адрес, $(2) – путь к миграциям, $(3) – команда (up/down)
define ch_migrate
$(MIGRATE) -path $(2) \
	-database "postgresql://$(POSTGRES_USER):$(POSTGRES_PASS)@$(POSTGRES_HOST):$(POSTGRES_PORT)/$(POSTGRES_DB)?sslmode=disable" \
	-verbose $(3)
endef

# Накат миграций для локальной базы Postgres
migration-local-up:
	$(call ch_migrate,$(CH_LOCAL_ADDR),$(MIGRATIONS_DIR),up)

# Откат миграций для локальной базы Postgres
migration-local-down:
	$(call ch_migrate,$(CH_LOCAL_ADDR),$(MIGRATIONS_DIR),down)
