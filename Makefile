.PHONY: run tidy clean test test-coverage build migrate-create migrate-apply migrate-rollback seed

# Main application entry point and binary name
MAIN_PATH=./main.go
BINARY_NAME=out/app

# Regex of the files ignored by the coverage report
COVERAGE_IGNORE=/Ledger/(main\.go|loader/|packages/(api|handlers|container)/|packages/infra/database/(connection\.go|models/))

-include .env

# Database migration and seeding configuration
DB_URL=postgres://$(DB_USERNAME):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/$(DB_NAME)?sslmode=disable
MIGRATIONS_DIR=file://migrations
SEEDS_DIR=file://seeds
SEEDS_REVISIONS_SCHEMA=ledger_seeds

run:
	@echo "Running the application..."
	go run $(MAIN_PATH)

build:
	@echo "Building the application..."
	go build -o $(BINARY_NAME) $(MAIN_PATH)

tidy:
	@echo "Updating and cleaning Go module dependencies..."
	go mod tidy

clean:
	@echo "Cleaning build artifacts and module cache..."
	go clean -modcache
	rm -rf out/

test:
	@echo "Running all project tests..."
	go test -v ./...

test-coverage:
	@echo "Running tests with coverage report..."
	go test -coverpkg=./... -coverprofile=coverage.tmp.out ./...
	@grep -vE "$(COVERAGE_IGNORE)" coverage.tmp.out > coverage.out
	@rm -f coverage.tmp.out
	go tool cover -func=coverage.out | tail -1
	go tool cover -html=coverage.out

migrate-create:
	@echo "Creating a new migration: $(name)"
	@atlas migrate diff $(name) --env gorm
	
migrate-hash:
	@echo "Generating migration hash..."
	@atlas migrate hash --env gorm

migrate-apply:
	@echo "Applying migrations to the database..."
	@atlas migrate apply --url "$(DB_URL)" --dir "$(MIGRATIONS_DIR)"

migrate-rollback:
	@echo "Rolling back the last migration..."
	@atlas migrate rollback --url "$(DB_URL)" --dir "$(MIGRATIONS_DIR)"

seed:
	@echo "Applying the seeds to the database..."
	@atlas migrate apply --url "$(DB_URL)" --dir "$(SEEDS_DIR)" --revisions-schema "$(SEEDS_REVISIONS_SCHEMA)" --allow-dirty
