# Trading App

A trading application with a React frontend and a Go microservices backend. Search securities, view the order book and market depth, calculate bond prices and yields, and manage orders in the blotter.

## Services

| Service | Role | Local port |
| --- | --- | --- |
| Gateway | HTTP API and authentication | 3001 |
| Users | User accounts and authentication over gRPC | 3030 |
| Securities | Security reference data over gRPC | 3031 |
| Orders | Order creation, matching, and market data over gRPC | 3033 |
| Calculator | Bond price, yield, and cashflow calculations over gRPC | 3034 |
| Notifications | Records order events from RabbitMQ and serves each user's notifications over gRPC | 3035 |
| Orders worker | Expires eligible orders, publishes events, and caches order-book levels in Redis | — |
| Frontend | React application | 8000 |

Only the gateway serves HTTP. Every other service exposes gRPC, including the standard health check, and reads only its own PostgreSQL database; the calculator has none and gets securities and UDI quotes from the securities service. Orders also uses Redis, and orders, notifications, and the gateway use RabbitMQ.

Each gRPC service has the same hexagonal layout under `internal/`: `domain` holds the business rules, `application` the use cases and the ports they need, and `adapters/in` and `adapters/out` connect them to gRPC, RabbitMQ, and PostgreSQL. Dependencies point inward, so `domain` and `application` never import an adapter. Infrastructure shared by the services lives in `backend/pkg`. `just backend new <name>` scaffolds a gRPC service.

## Modular monolith

`backend/app` runs the whole backend in one process: the gateway, users, securities, calculator, orders with its worker, and notifications. The modules call each other through their `api` packages instead of over gRPC. The HTTP API is the same, so the frontend needs no changes. PostgreSQL is the only server it needs: the order book cache and live updates are kept in memory. The separate services still work as described below, with Redis and RabbitMQ.

```sh
just backend setup            # creates backend/app/config/config.yaml if missing
docker compose up -d postgres # the monolith only needs PostgreSQL
just backend app seed         # create the database, apply migrations, load securities
just backend run app          # http://localhost:3001
just web                      # in another terminal
```

It uses one database, `trading_app`, with a schema per module (`users`, `securities`, `orders`, and `notifications`). It does not read or change the `trading_users`, `trading_securities`, `trading_orders`, and `trading_notifications` databases of the separate services. Use `just backend app migrate` to apply new migrations and `just backend app status` to list them.

Run a single copy of the app. Live order book and notification updates only reach clients connected to the process that handled the order, so a second copy would miss some of them. Order events are saved in PostgreSQL with the order and delivered at least once, so a restart does not lose notifications.

An `api` package only connects the module to the use cases that its gRPC service also runs, so business rules are never duplicated. It does translate errors itself: when a gRPC handler maps a new domain error, add it to that module's `api` package too.

To add a dependency between modules, declare the interface in the module that needs it and implement it in `backend/app/providers.go`.

### Docker images

```sh
cd backend
docker build -f app/Dockerfile --target app -t trading-app .
docker build -f app/Dockerfile --target migrate -t trading-app-migrate .

docker run --rm -e DATABASE_URL='postgres://user:password@host:5432/trading_app?sslmode=disable' trading-app-migrate up
docker run -d -p 127.0.0.1:3001:3001 -v /path/to/config.yaml:/app/config/config.yaml:ro trading-app
```

Run `trading-app-migrate seed` the same way to load the securities. Secrets can come from the environment instead of the config file: `DATABASE_PASSWORD`, `TOKEN_SECRET`, and `COOKIE_SECRET`. Keys that contain an underscore, such as `max_conns`, can only be set in the file.

To share PostgreSQL with other projects, give this app its own database. It opens up to 4 × `max_conns` PostgreSQL connections.

## Getting started

Prerequisites: Go 1.26+, Node.js 24+, pnpm, Docker Compose, [just](https://just.systems), and [dbmate](https://github.com/amacneil/dbmate). `buf` and `sqlc` are needed only for code generation.

From the repository root:

```sh
just backend setup               # create local service configs if missing
cp frontend/.env.example frontend/.env
just install                     # install frontend dependencies
docker compose up -d             # start PostgreSQL, Redis, and RabbitMQ
just migrate all                 # create databases and apply migrations
just backend securities seed     # load UDI quotes and securities
```

The Compose Redis instance has no password. Set `redis.password` to an empty string in `backend/orders/config/config.yaml` for this local setup. Check the other local configuration values as needed; the gateway and users token secrets must match. Local `config.yaml` and `.env` files are ignored by Git.

With [Zellij](https://zellij.dev/) and Python 3 installed, start the frontend and backend services in separate tabs with `just zellij`. Run the setup and infrastructure commands above first. The layout also starts the notifications service, and exited commands remain visible in their tabs. Use `Alt` + the left or right arrow key to move between tabs. Run `just zellij-stop` from another terminal to close the session and stop its processes; detaching leaves them running. Stop the infrastructure separately with `docker compose down`.

Alternatively, run each service in a separate terminal:

```sh
just backend run users
just backend run securities
just backend run calculator
just backend run orders
just backend orders run-worker
just backend run notifications
just backend run gateway
just web
```

Open `http://localhost:8000`. The frontend development server proxies `/api` to the gateway. To stop the infrastructure, run `docker compose down`.

## Securities and calculator

The securities seed imports historical UDI quotes from `backend/securities/internal/adapters/out/postgres/seed_data/udi.csv` without overwriting existing dates, then loads reference and synthetic bonds. The supplied quotes end on **2026-11-19**. Udibono seed rows require a quote dated today or earlier, and the calculator requires a quote for the exact settlement date. Add newer quotes to the CSV or database when needed, then rerun `just backend securities seed`.

The calculator exposes price, yield, and cashflow calculations through `/api/v0/calculator`. The order form can enter a price or yield and preview the other value. Limit orders require an expiration; a separate worker expires eligible orders.

The current calculator infers the coupon rate from the security name, defaults to 5% if it cannot find one, and assumes a 182-day coupon period and 360-day basis. Review these assumptions before relying on calculated values.

## Development commands

Each backend service provides `run`, `build`, `test`, `fmt`, `vet`, and `tidy` recipes. For example:

```sh
just backend test all
just backend build orders         # builds both the orders service and worker
just backend orders build-worker  # builds only the worker
just backend fmt                 # format all Go code
just frontend format             # format the frontend with Prettier
just frontend lint
just frontend test
just frontend build
```

GitHub Actions (`.github/workflows/ci.yml`) runs on pull requests and on pushes to `main`. It checks formatting, vets and tests every Go module (including the PostgreSQL, Redis, and RabbitMQ integration tests), and lints, tests, and builds the frontend. CI reports unformatted files but does not rewrite them.

Users, securities, orders, and notifications own database migrations. Use a service name or `all`:

```sh
just migrate orders  # apply pending migrations; `just up orders` is equivalent
just down orders     # roll back the last migration batch
just clean orders    # drop the database and reapply migrations
```

The same commands are available through each service's justfile, for example `just backend orders up`. `just backend schema users` regenerates a schema file, and `just backend gen-proto` generates Go protobuf code from `backend/proto`.

## Testing

| Area | What the tests cover |
| --- | --- |
| Gateway | Login and password reset endpoints, sessions, cookies, CSRF, rate limiting, error responses, order-book and notification streams, and server shutdown |
| Users | Registration, login, password reset, password hashing, input validation, and email delivery |
| Orders | Order rules, matching engine (full, partial, and market matches), price and yield completion, and event publishing |
| Securities | UDI quotes and unknown securities over gRPC |
| Calculator | Bond terms, coupon schedules, pricing, UDI conversion, and the gRPC API |
| Notifications | Recording events once, listing and marking as read, access per user, live signals, and example config |
| Shared packages (`pkg`) | JWTs, gRPC request metadata, and RabbitMQ retries and dead-lettering |
| Frontend | CSRF cookies, error messages, and API retries |

The rest of the securities service and the frontend pages and components have no tests yet.

Run the tests from the repository root:

```sh
just backend test all                 # every backend service
just backend test orders              # one service
(cd backend && go test ./pkg/...)     # shared packages, not included in `all`
just frontend test                    # frontend (run `just install` first)
```

The integration tests are skipped by default. To include them, start PostgreSQL, Redis, and RabbitMQ, then set these variables:

```sh
docker compose up -d --wait postgres redis rabbitmq
NOTIFICATION_INTEGRATION=1 \
TEST_DATABASE_URL='postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable' \
TEST_REDIS_ADDR=localhost:6379 \
  just backend test all
```

They create temporary schemas, keys, and queues and remove them afterwards.

## Authentication

The gateway accepts bearer tokens and browser session cookies. Cookie-authenticated state-changing requests require the signed CSRF cookie value in the `X-CSRF-Token` header. Login and registration issue the session and CSRF cookies; logout clears them. Configure cookie and token settings in the gateway and users service configs. The frontend's `VITE_CSRF_COOKIE_NAME` must match the gateway's `cookie.csrfname`.

The gateway API includes authentication, securities, orders, order-book streaming, and calculator endpoints. See `backend/gateway/api/openapi.yaml` for the documented API and [frontend/README.md](frontend/README.md) for frontend details.
