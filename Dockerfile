FROM golang:1.23-alpine AS builder
WORKDIR /app
COPY go.mod ./
COPY main.go ./
RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -o duckgo .

FROM alpine:3.20
WORKDIR /app
COPY --from=builder /app/duckgo .
EXPOSE 8080
CMD ["./duckgo"]
