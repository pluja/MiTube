LIBRARY ?= dev-library
DATA    ?= data
SOURCES ?= sources
BULK    ?= 0

.PHONY: build web run test dev sample seed dev-seed demo dev-demo image clean

build: web          ## Build the single binary (bin/mitube) with the UI embedded
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/mitube .

web:
	cd web && npm ci --silent && npm run build
	touch web/dist/.gitkeep

run: build          ## Build and serve $(LIBRARY) on :8080
	bin/mitube -library $(LIBRARY) -data $(DATA) -sources $(SOURCES)

test:               ## Go tests (incl. guest-link security tests)
	go test ./...

# Ctrl-C stops both. Go code isn't hot-reloaded: restart `make dev` after
# backend changes (the UI reloads by itself).
dev:                ## Go API on :8080 + Vite hot reload on :5173
	@test -f web/dist/index.html || $(MAKE) web
	@trap 'trap - INT TERM EXIT; kill 0' INT TERM EXIT; go run . -library $(LIBRARY) -data $(DATA) -sources $(SOURCES) & (cd web && npm run dev)

sample:             ## Generate a fake library of test clips
	scripts/make-sample-library.sh $(LIBRARY)

seed:               ## Fresh demo in seed/ (accounts, playlists, comments…); BULK=20000 for a big library
	go run ./scripts/seed -bulk $(BULK)

dev-seed:           ## make dev on the seeded demo
	$(MAKE) dev LIBRARY=seed/library DATA=seed/data SOURCES=seed/sources

demo:               ## Fresh demo/ of real footage (~600 MB; downloads are cached)
	go run ./scripts/demo

dev-demo:           ## make dev on demo/
	$(MAKE) dev LIBRARY=demo/library DATA=demo/data SOURCES=demo/sources

image:              ## Build the container image
	docker build -t mitube .

clean:
	rm -rf bin web/dist/assets web/dist/*.* 
