FROM golang:1.21-alpine AS builder

WORKDIR /build

# Copy go mod files first for better caching
COPY go.mod go.sum ./
RUN go mod download

# Copy all source code (respects .dockerignore)
COPY cmd ./cmd
COPY internal ./internal
COPY pkg ./pkg

# Build the application
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o dns-pihole ./cmd/dns-pihole

FROM alpine:latest

RUN apk --no-cache add ca-certificates

WORKDIR /root/

COPY --from=builder /build/dns-pihole .

EXPOSE 7100

CMD ["./dns-pihole"]
