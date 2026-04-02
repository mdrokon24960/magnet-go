# ═══════════════════════════════════════════════════════════════════════════════
#  Magnet — AI-Powered Ticket Management System
#  Makefile
# ═══════════════════════════════════════════════════════════════════════════════

.PHONY: help \
        up down down-volumes restart \
        up-infra down-infra \
        up-identity up-ticket up-ai up-gateway up-notification up-admin \
        build build-identity build-ticket build-ai build-gateway build-notification \
        logs logs-identity logs-ticket logs-ai logs-gateway logs-notification logs-infra \
        ps status \
        migrate-identity migrate-ticket \
        sqlc-identity sqlc-ticket \
        proto \
        test test-identity test-ticket test-ai test-gateway \
        lint \
        clean clean-volumes \
        shell-db shell-mq shell-redis \
        health admin seed-admin


# ── Colours ───────────────────────────────────────────────────────────────────
RESET  := \033[0m
BOLD   := \033[1m
GREEN  := \033[32m
CYAN   := \033[36m
YELLOW := \033[33m
RED    := \033[31m

# ── Variables ─────────────────────────────────────────────────────────────────
COMPOSE         := docker compose
COMPOSE_FILE    := docker-compose.yml

DB_URL          := postgres://magnet:magnet_secret@localhost:5432/magnet?sslmode=disable

IDENTITY_DIR    := ./services/identity
TICKET_DIR      := ./services/ticket
AI_DIR          := ./services/ai-classifier
GATEWAY_DIR     := ./services/admin-gateway
NOTIF_DIR       := ./services/notification
INFRA_DIR       := ./infra

# To run migrations without installing tools locally, we use the official Docker image.
MIGRATE         := docker run --rm -v $(PWD):/project --network=host migrate/migrate
SQLC            := sqlc     # install: go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest
PROTOC          := protoc   # install: apt/brew install protoc


# ─────────────────────────────────────────────────────────────────────────────
#  DEFAULT — help
# ─────────────────────────────────────────────────────────────────────────────

help: ## Show this help
	@printf "\n$(BOLD)$(CYAN)Magnet Makefile$(RESET)\n\n"
	@awk 'BEGIN {FS = ":.*##"; printf "$(BOLD)%-28s$(RESET) %s\n","Target","Description"; \
	             printf "%-28s %s\n","──────","──────────"} \
	      /^[a-zA-Z_-]+:.*?##/ { printf "  $(GREEN)%-26s$(RESET) %s\n", $$1, $$2 }' $(MAKEFILE_LIST)
	@echo ""


# ─────────────────────────────────────────────────────────────────────────────
#  LIFECYCLE — full stack
# ─────────────────────────────────────────────────────────────────────────────

up: ## Start the entire stack (build if needed)
	@printf "$(BOLD)$(GREEN)▶  Starting all services…$(RESET)\n"
	$(COMPOSE) -f $(COMPOSE_FILE) up --build -d
	@printf "$(GREEN)✔  Stack is up. Run 'make ps' to check status.$(RESET)\n"

down: ## Stop all containers (keep volumes)
	@printf "$(BOLD)$(YELLOW)▶  Stopping all services…$(RESET)\n"
	$(COMPOSE) -f $(COMPOSE_FILE) down
	@printf "$(GREEN)✔  Done.$(RESET)\n"

down-volumes: ## Stop all containers AND delete all volumes (destructive!)
	@printf "$(BOLD)$(RED)▶  Stopping all services and removing volumes…$(RESET)\n"
	$(COMPOSE) -f $(COMPOSE_FILE) down -v --remove-orphans
	@printf "$(GREEN)✔  Done. All data wiped.$(RESET)\n"

restart: ## Restart all containers
	@printf "$(BOLD)$(CYAN)▶  Restarting all services…$(RESET)\n"
	$(COMPOSE) -f $(COMPOSE_FILE) restart
	@printf "$(GREEN)✔  Done.$(RESET)\n"


# ─────────────────────────────────────────────────────────────────────────────
#  INFRA ONLY  (postgres + rabbitmq + redis + mailpit)
# ─────────────────────────────────────────────────────────────────────────────

up-infra: ## Start only infrastructure (postgres, rabbitmq, redis, mailpit)
	@printf "$(BOLD)$(GREEN)▶  Starting infrastructure services…$(RESET)\n"
	$(COMPOSE) -f $(COMPOSE_FILE) up -d postgres rabbitmq redis mailpit
	@printf "$(GREEN)✔  Infra up. Postgres=5432  RabbitMQ=15672  Redis=6379  Mailpit=8025$(RESET)\n"

down-infra: ## Stop only infrastructure services
	@printf "$(BOLD)$(YELLOW)▶  Stopping infrastructure services…$(RESET)\n"
	$(COMPOSE) -f $(COMPOSE_FILE) stop postgres rabbitmq redis mailpit
	@printf "$(GREEN)✔  Done.$(RESET)\n"


# ─────────────────────────────────────────────────────────────────────────────
#  INDIVIDUAL SERVICES
# ─────────────────────────────────────────────────────────────────────────────

up-identity: ## Start (or recreate) only the identity service
	$(COMPOSE) -f $(COMPOSE_FILE) up --build -d identity

up-ticket: ## Start (or recreate) only the ticket service
	$(COMPOSE) -f $(COMPOSE_FILE) up --build -d ticket

up-ai: ## Start (or recreate) only the ai-classifier service
	$(COMPOSE) -f $(COMPOSE_FILE) up --build -d ai-classifier

up-gateway: ## Start (or recreate) only the admin-gateway service
	$(COMPOSE) -f $(COMPOSE_FILE) up --build -d admin-gateway

up-notification: ## Start (or recreate) only the notification service
	$(COMPOSE) -f $(COMPOSE_FILE) up --build -d notification

up-nginx: ## Start (or recreate) only nginx
	$(COMPOSE) -f $(COMPOSE_FILE) up --build -d nginx


# ─────────────────────────────────────────────────────────────────────────────
#  BUILD (Docker images only, no start)
# ─────────────────────────────────────────────────────────────────────────────

build: ## Build all service images
	@printf "$(BOLD)$(CYAN)▶  Building all images…$(RESET)\n"
	$(COMPOSE) -f $(COMPOSE_FILE) build --parallel
	@printf "$(GREEN)✔  All images built.$(RESET)\n"

build-identity: ## Build the identity service image
	$(COMPOSE) -f $(COMPOSE_FILE) build identity

build-ticket: ## Build the ticket service image
	$(COMPOSE) -f $(COMPOSE_FILE) build ticket

build-ai: ## Build the ai-classifier service image
	$(COMPOSE) -f $(COMPOSE_FILE) build ai-classifier

build-gateway: ## Build the admin-gateway service image
	$(COMPOSE) -f $(COMPOSE_FILE) build admin-gateway

build-notification: ## Build the notification service image
	$(COMPOSE) -f $(COMPOSE_FILE) build notification


# ─────────────────────────────────────────────────────────────────────────────
#  LOGS
# ─────────────────────────────────────────────────────────────────────────────

logs: ## Tail logs from all services
	$(COMPOSE) -f $(COMPOSE_FILE) logs -f

logs-identity: ## Tail logs from identity
	$(COMPOSE) -f $(COMPOSE_FILE) logs -f identity

logs-ticket: ## Tail logs from ticket
	$(COMPOSE) -f $(COMPOSE_FILE) logs -f ticket

logs-ai: ## Tail logs from ai-classifier
	$(COMPOSE) -f $(COMPOSE_FILE) logs -f ai-classifier

logs-gateway: ## Tail logs from admin-gateway
	$(COMPOSE) -f $(COMPOSE_FILE) logs -f admin-gateway

logs-notification: ## Tail logs from notification
	$(COMPOSE) -f $(COMPOSE_FILE) logs -f notification

logs-infra: ## Tail logs from infra services only
	$(COMPOSE) -f $(COMPOSE_FILE) logs -f postgres rabbitmq redis


# ─────────────────────────────────────────────────────────────────────────────
#  STATUS
# ─────────────────────────────────────────────────────────────────────────────

ps: ## Show running containers and ports
	$(COMPOSE) -f $(COMPOSE_FILE) ps

status: ps ## Alias for 'ps'


# ─────────────────────────────────────────────────────────────────────────────
#  TOOLING (Docker-based to avoid local dependency issues)
# ─────────────────────────────────────────────────────────────────────────────
COMPOSE = docker compose
MIGRATE = docker run --rm -v $(shell pwd):/project --network=host migrate/migrate
SQLC    = docker run --rm -v $(shell pwd):/project -w /project sqlc/sqlc
PROTOC  = docker run --rm -v $(shell pwd):/project -w /project rvolosatovs/protoc


# ─────────────────────────────────────────────────────────────────────────────
#  DATABASE MIGRATIONS
# ─────────────────────────────────────────────────────────────────────────────

migrate-identity: ## Run identity DB migrations (up)
	@printf "$(BOLD)$(CYAN)▶  Running identity migrations…$(RESET)\n"
	$(MIGRATE) -path /project/services/identity/migrations -database "$(DB_URL)&x-migrations-table=schema_migrations_identity" up
	@printf "$(GREEN)✔  Identity migrations applied.$(RESET)\n"

migrate-ticket: ## Run ticket DB migrations (up)
	@printf "$(BOLD)$(CYAN)▶  Running ticket migrations…$(RESET)\n"
	$(MIGRATE) -path /project/services/ticket/migrations -database "$(DB_URL)&x-migrations-table=schema_migrations_ticket" up
	@printf "$(GREEN)✔  Ticket migrations applied.$(RESET)\n"

migrate-all: migrate-identity migrate-ticket ## Run all migrations

migrate-identity-down: ## Rollback identity migrations (1 step)
	$(MIGRATE) -path /project/services/identity/migrations -database "$(DB_URL)&x-migrations-table=schema_migrations_identity" down 1

migrate-ticket-down: ## Rollback ticket migrations (1 step)
	$(MIGRATE) -path /project/services/ticket/migrations -database "$(DB_URL)&x-migrations-table=schema_migrations_ticket" down 1


# ─────────────────────────────────────────────────────────────────────────────
#  SQLC CODE GENERATION
# ─────────────────────────────────────────────────────────────────────────────

sqlc-identity: ## Run sqlc generate for identity service
	@printf "$(BOLD)$(CYAN)▶  Generating identity repository code…$(RESET)\n"
	$(SQLC) generate -f services/identity/sqlc.yaml
	@printf "$(GREEN)✔  Done.$(RESET)\n"

sqlc-ticket: ## Run sqlc generate for ticket service
	@printf "$(BOLD)$(CYAN)▶  Generating ticket repository code…$(RESET)\n"
	$(SQLC) generate -f services/ticket/sqlc.yaml
	@printf "$(GREEN)✔  Done.$(RESET)\n"

sqlc: sqlc-identity sqlc-ticket ## Run sqlc generate for all services


# ─────────────────────────────────────────────────────────────────────────────
#  PROTOBUF
# ─────────────────────────────────────────────────────────────────────────────

proto: ## Regenerate gRPC stubs from .proto files
	@printf "$(BOLD)$(CYAN)▶  Generating protobuf stubs…$(RESET)\n"
	$(PROTOC) --proto_path=. --go_out=infra --go_opt=paths=source_relative --go-grpc_out=infra --go-grpc_opt=paths=source_relative proto/identity.proto proto/ticket.proto
	@printf "$(GREEN)✔  Stubs written to infra/proto/.$(RESET)\n"


# ─────────────────────────────────────────────────────────────────────────────
#  TESTS
# ─────────────────────────────────────────────────────────────────────────────

test: ## Run tests for all Go modules
	@printf "$(BOLD)$(CYAN)▶  Running all tests…$(RESET)\n"
	go test ./...
	@printf "$(GREEN)✔  All tests passed.$(RESET)\n"

test-identity: ## Run tests for the identity service
	cd $(IDENTITY_DIR) && go test ./... -v

test-ticket: ## Run tests for the ticket service
	cd $(TICKET_DIR) && go test ./... -v

test-ai: ## Run tests for the ai-classifier service
	cd $(AI_DIR) && go test ./... -v

test-gateway: ## Run tests for the admin-gateway service
	cd $(GATEWAY_DIR) && go test ./... -v

test-infra: ## Run tests for the infra module
	cd $(INFRA_DIR) && go test ./... -v


# ─────────────────────────────────────────────────────────────────────────────
#  LINT  (requires golangci-lint)
# ─────────────────────────────────────────────────────────────────────────────

lint: ## Run golangci-lint across the workspace
	@printf "$(BOLD)$(CYAN)▶  Linting…$(RESET)\n"
	golangci-lint run ./...
	@printf "$(GREEN)✔  Lint passed.$(RESET)\n"

lint-identity: ## Lint identity service only
	cd $(IDENTITY_DIR) && golangci-lint run ./...

lint-ticket: ## Lint ticket service only
	cd $(TICKET_DIR) && golangci-lint run ./...


# ─────────────────────────────────────────────────────────────────────────────
#  INTERACTIVE SHELLS
# ─────────────────────────────────────────────────────────────────────────────

shell-db: ## Open a psql shell inside the running postgres container
	$(COMPOSE) -f $(COMPOSE_FILE) exec postgres psql -U magnet -d magnet

shell-mq: ## Open the RabbitMQ management CLI shell
	$(COMPOSE) -f $(COMPOSE_FILE) exec rabbitmq rabbitmqctl status

shell-redis: ## Open a redis-cli shell inside the running redis container
	$(COMPOSE) -f $(COMPOSE_FILE) exec redis redis-cli -a magnet_secret


# ─────────────────────────────────────────────────────────────────────────────
#  HEALTH CHECK
# ─────────────────────────────────────────────────────────────────────────────

health: ## Ping all service HTTP /health endpoints
	@printf "$(BOLD)$(CYAN)▶  Health checks…$(RESET)\n"
	@curl -sf http://localhost:8081/health && printf " $(GREEN)identity  [OK]$(RESET)\n" || printf " $(RED)identity  [FAIL]$(RESET)\n"
	@curl -sf http://localhost:8082/health && printf " $(GREEN)ticket    [OK]$(RESET)\n" || printf " $(RED)ticket    [FAIL]$(RESET)\n"
	@curl -sf http://localhost:8083/health && printf " $(GREEN)ai        [OK]$(RESET)\n" || printf " $(RED)ai        [FAIL]$(RESET)\n"
	@curl -sf http://localhost:8084/health && printf " $(GREEN)gateway   [OK]$(RESET)\n" || printf " $(RED)gateway   [FAIL]$(RESET)\n"


admin: ## Run the admin frontend locally (Vite dev server)
	@printf "$(BOLD)$(CYAN)▶  Starting Admin Frontend…$(RESET)\n"
	cd frontend/admin && npm run dev


seed-admin: ## Seed the system with a super-admin user (admin@magnet.ai)
	@printf "$(BOLD)$(CYAN)▶  Seeding Admin User…$(RESET)\n"
	@export DATABASE_URL="postgres://magnet:magnet_secret@localhost:5432/magnet?sslmode=disable" && cd services/identity && go run cmd/seed/main.go


# ─────────────────────────────────────────────────────────────────────────────
#  CLEAN
# ─────────────────────────────────────────────────────────────────────────────

clean: down ## Stop containers and remove images built by compose
	$(COMPOSE) -f $(COMPOSE_FILE) down --rmi local --remove-orphans
	@printf "$(GREEN)✔  Images cleaned.$(RESET)\n"

clean-volumes: down-volumes ## Alias: stop + remove containers, images and volumes
	@printf "$(GREEN)✔  Full clean done.$(RESET)\n"
