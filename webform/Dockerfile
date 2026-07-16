FROM golang:1.24-alpine AS builder
WORKDIR /app
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /server ./cmd/server
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /migrate ./cmd/migrate
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /loadgen ./cmd/loadgen

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /server /server
COPY --from=builder /migrate /migrate
COPY --from=builder /loadgen /loadgen
COPY migrations/ /migrations/
EXPOSE 8080
ENTRYPOINT ["/server"]
