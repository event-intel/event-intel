# syntax=docker/dockerfile:1.6
FROM golang:1.22-alpine AS build
WORKDIR /src

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -ldflags '-s -w' -o /out/server ./cmd/server
RUN CGO_ENABLED=0 go build -ldflags '-s -w' -o /out/auth-stub ./cmd/auth-stub

FROM alpine:3.19
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=build /out/server /app/server
COPY --from=build /out/auth-stub /app/auth-stub
EXPOSE 8080
ENTRYPOINT ["/app/server"]
