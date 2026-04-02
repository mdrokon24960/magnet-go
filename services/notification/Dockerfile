# syntax=docker/dockerfile:1
FROM golang:1.22-alpine AS builder

WORKDIR /app

# go.work references ALL service modules — copy the entire workspace so
# the Go toolchain can resolve every module listed in go.work.
COPY go.work go.work.sum ./
COPY infra/ infra/
COPY services/ services/

RUN cd services/notification && CGO_ENABLED=0 GOOS=linux go build -o /notification ./cmd/main.go

FROM alpine:3.19
RUN apk add --no-cache ca-certificates tzdata

WORKDIR /root/
COPY --from=builder /notification .

CMD ["./notification"]
