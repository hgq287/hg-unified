# syntax=docker/dockerfile:1

FROM golang:1.24-alpine AS builder
WORKDIR /src

COPY backend/go.mod backend/go.sum ./
RUN go mod download

COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/mock ./cmd/mock \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker

FROM alpine:3.21
RUN adduser -D -H -u 10001 appuser
WORKDIR /app

COPY --from=builder /out/api /app/api
COPY --from=builder /out/mock /app/mock
COPY --from=builder /out/worker /app/worker
COPY contracts/openapi.yaml /app/contracts/openapi.yaml

ENV OPENAPI_PATH=/app/contracts/openapi.yaml
USER appuser

EXPOSE 8080 50051
ENTRYPOINT ["/app/api"]
