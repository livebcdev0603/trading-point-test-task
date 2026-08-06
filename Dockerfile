FROM golang:1.26-alpine AS builder

RUN apk add --no-cache ca-certificates git

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG TARGETOS
ARG TARGETARCH

RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} \
    go build -trimpath -ldflags="-s -w" -o /out/company-service ./cmd/server

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S app \
    && adduser -S -G app app

WORKDIR /app

COPY --from=builder /out/company-service /app/company-service
COPY configs/config.yaml /app/configs/config.yaml
COPY migrations /app/migrations

USER app

EXPOSE 8080

ENTRYPOINT ["/app/company-service"]
CMD ["-config", "/app/configs/config.yaml", "-migrations", "/app/migrations"]
