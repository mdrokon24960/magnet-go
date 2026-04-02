FROM golang:1.22-alpine AS builder

WORKDIR /app

COPY go.work go.work.sum ./
COPY infra/ infra/
COPY services/ services/

RUN cd services/ai-classifier && CGO_ENABLED=0 GOOS=linux go build -o /ai-service ./cmd/main.go

FROM alpine:3.19

RUN apk --no-cache add ca-certificates

WORKDIR /root/
COPY --from=builder /ai-service .

EXPOSE 8083 50053

CMD ["./ai-service"]
