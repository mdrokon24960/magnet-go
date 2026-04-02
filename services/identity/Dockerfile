FROM golang:1.22-alpine AS builder

WORKDIR /app

# The build context will be the root `/magnet` directory.
# Copy the workspace modules.
COPY go.work go.work.sum ./
COPY infra/ infra/
COPY services/ services/

# Build the identity binary
RUN cd services/identity && CGO_ENABLED=0 GOOS=linux go build -o /identity-service ./cmd/main.go

# Minimal runtime image
FROM alpine:3.19

RUN apk --no-cache add ca-certificates

WORKDIR /root/
COPY --from=builder /identity-service .

EXPOSE 8081 50051

CMD ["./identity-service"]
