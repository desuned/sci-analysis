.PHONY: logs-app logs-pg

# Логи контейнера с приложением
logs-app:
	docker logs sci-analysis -f -n 100

# Логи контейнера с базой postgres
logs-pg:
	docker logs sci-postgres -f -n 100
