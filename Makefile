.PHONY: help dev web-dev web-build web-lint go-run go-test python-run python-test up down

help:
	@echo "dev         Start the Vite website"
	@echo "web-build   Build the website for production"
	@echo "web-lint    Lint the website"
	@echo "go-run      Start the Go API"
	@echo "go-test     Run Go API tests"
	@echo "python-run  Start the Python API (install requirements first)"
	@echo "python-test Run Python API tests"
	@echo "up          Start the full Docker Compose stack"
	@echo "down        Stop the Docker Compose stack"

dev: web-dev

web-dev:
	npm --prefix frontend run dev

web-build:
	npm --prefix frontend run build

web-lint:
	npm --prefix frontend run lint

go-run:
	cd backend/go-api && go run ./cmd/api

go-test:
	cd backend/go-api && go test ./...

python-run:
	cd backend/python-service && python -m uvicorn app.main:app --reload

python-test:
	cd backend/python-service && python -m pytest

up:
	docker compose up --build

down:
	docker compose down
