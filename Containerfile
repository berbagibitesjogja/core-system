FROM golang:1.26-alpine AS builder

WORKDIR /app

RUN apk add --no-cache ca-certificates git

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /app/bin/core-system-golang ./cmd/api/main.go

FROM alpine:3.24

RUN apk --no-cache add ca-certificates tzdata

RUN addgroup -S appgroup && adduser -S appuser -G appgroup

WORKDIR /app
COPY --from=builder /app/bin/core-system-golang /app/core-system-golang

USER appuser

EXPOSE 8080

ENTRYPOINT ["/app/core-system-golang"]
