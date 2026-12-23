.PHONY: up down logs run pretty stats clean

SCENARIOS ?=
ROUNDS ?=
LOAD_MODE ?=

up:
	docker compose up -d --build

down:
	docker compose down --remove-orphans

logs:
	docker compose logs -f

clean:
	rm -f output/traces.otlp.jsonl output/traces.protojson.jsonl output/traces.pretty.json

run: clean
	LOAD_MODE="$(LOAD_MODE)" ROUNDS="$(ROUNDS)" SCENARIOS="$(SCENARIOS)" \
		docker compose up --build --abort-on-container-exit --exit-code-from loadgen
	docker compose down --remove-orphans

pretty:
	@if [ ! -f output/traces.otlp.jsonl ]; then echo "output/traces.otlp.jsonl not found"; exit 1; fi
	jq -s '.' output/traces.otlp.jsonl > output/traces.pretty.json
	@echo "Written output/traces.pretty.json"

stats:
	@python3 -c 'import json, collections; \
lines = [json.loads(l) for l in open("output/traces.otlp.jsonl") if l.strip()]; \
services = collections.Counter(); kinds = collections.Counter(); scenarios = collections.Counter(); links = 0; \
[ (services.update([next((a["value"]["stringValue"] for a in rs.get("resource",{}).get("attributes",[]) if a["key"]=="service.name"), "<missing>")]), \
   [ (kinds.update([s.get("kind","")]), \
      scenarios.update([a["value"]["stringValue"] for a in s.get("attributes",[]) if a["key"]=="app.scenario"]), \
      globals().__setitem__("links", links + len(s.get("links",[])))) \
     for ss in rs.get("scopeSpans",[]) for s in ss.get("spans",[]) ]) \
  for req in lines for rs in req.get("resourceSpans",[]) ]; \
print("Batches:", len(lines)); \
print("ResourceSpans by service:", dict(services)); \
print("Spans by kind:", dict(kinds)); \
print("Total span links:", links); \
print("Root spans by app.scenario:", dict(scenarios))'
