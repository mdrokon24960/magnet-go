FROM golang:1.22-alpine AS builder

WORKDIR /app

COPY go.work go.work.sum ./
COPY infra/ infra/
COPY services/ services/

RUN cd services/admin-gateway && CGO_ENABLED=0 GOOS=linux go build -o /admin-gateway ./cmd/main.go

FROM alpine:3.19

RUN apk --no-cache add ca-certificates

WORKDIR /root/
COPY --from=builder /admin-gateway .

EXPOSE 8084 50054

CMD ["./admin-gateway"]
