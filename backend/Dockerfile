# ====================================================================
# Dockerfile for Go Backend Service
# ====================================================================
FROM golang:1.22-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /server ./cmd/server

FROM alpine:3.19

WORKDIR /app
RUN apk --no-cache add ca-certificates tzdata curl

COPY --from=builder /server /app/server
COPY migrations/ /app/migrations/

EXPOSE 8080

CMD ["/app/server"]
