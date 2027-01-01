# Build from the backend directory:
#   docker build -f app/Dockerfile --target app -t trading-app .
#   docker build -f app/Dockerfile --target migrate -t trading-app-migrate .

# Compiles on the host architecture, because emulating another one can crash Go.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -o /out/app ./app

# One-off image: applies the migrations to DATABASE_URL, or runs "seed".
FROM ghcr.io/amacneil/dbmate:2 AS migrate
WORKDIR /db
COPY app/db.sh app/db.sh
COPY users/internal/adapters/out/postgres/migrations users/internal/adapters/out/postgres/migrations
COPY securities/internal/adapters/out/postgres securities/internal/adapters/out/postgres
COPY orders/internal/adapters/out/postgres/migrations orders/internal/adapters/out/postgres/migrations
COPY notifications/internal/adapters/out/postgres/migrations notifications/internal/adapters/out/postgres/migrations
ENTRYPOINT ["/db/app/db.sh"]
CMD ["up"]

# Mount the configuration at /app/config/config.yaml.
FROM gcr.io/distroless/static-debian12:nonroot AS app
WORKDIR /app
COPY --from=build /out/app /app/app
ENV SERVER_HOST=0.0.0.0
EXPOSE 3001
ENTRYPOINT ["/app/app"]
