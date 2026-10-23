# syntax=docker/dockerfile:1.6

# ====================================================================
# Build Stage
# ====================================================================
FROM golang:1.25-alpine AS build

WORKDIR /src

RUN apk add --no-cache git

COPY go.mod go.sum* ./
RUN go mod download

COPY . .

# Сборка всех необходимых бинарников для бэкенда и заглушек
RUN CGO_ENABLED=0 go build -ldflags '-s -w' -o /out/server ./cmd/server
RUN CGO_ENABLED=0 go build -ldflags '-s -w' -o /out/auth-stub ./cmd/auth-stub
RUN CGO_ENABLED=0 go build -ldflags '-s -w' -o /out/seeder ./cmd/seeder

# ====================================================================
# Runtime Stage
# ====================================================================
FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata curl

WORKDIR /app

# Копируем скомпилированные бинарники
COPY --from=build /out/server /app/server
COPY --from=build /out/auth-stub /app/auth-stub
COPY --from=build /out/seeder /app/seeder

# Копируем миграции, если они используются в проекте
COPY --from=build /src/migrations/ /app/migrations/

EXPOSE 8080 50051 8081

# По умолчанию запускаем сервер (в compose.yaml команда может переопределяться)
ENTRYPOINT ["/app/server"]
