.PHONY: client-pg

client-pg:
	docker exec -it sci-postgres psql -U $(POSTGRES_USER) -d $(POSTGRES_DB)