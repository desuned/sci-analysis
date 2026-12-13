.PHONY: docker-up-pg docker-down-pg docker-restart-pg docker-up-app docker-down-app docker-restart-app docker-push env-tag

# Поднятие контейнера с базой postgres
docker-up-pg:
	$(COMPOSE) up -d sci-postgres

# Удаление контейнера с базой postgres
docker-down-pg:
	$(COMPOSE) stop sci-postgres
	$(COMPOSE) rm -f sci-postgres
	docker volume rm -f sci_data sci_logs

# Удаление и поднятие исходной базы postgres
docker-restart-pg: docker-down-pg docker-up-pg

# Поднятие контейнера с приложением
docker-up-app:
	$(COMPOSE_APP) build --no-cache sci
	$(COMPOSE_APP) up -d sci

# Удаление контейнера с приложением
docker-down-app:
	$(COMPOSE_APP) stop sci
	$(COMPOSE_APP) rm -f sci

# Удаление и поднятие контейнера с приложением
docker-restart-app: docker-down-app docker-up-app
