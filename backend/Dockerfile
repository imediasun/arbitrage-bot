FROM golang:1.23-alpine

WORKDIR /app

ENV TZ=UTC
ENV GOFLAGS="-mod=vendor"
RUN apk add --no-cache tzdata

COPY ./backend/go.mod ./
COPY ./backend/go.sum ./
COPY ./backend/vendor ./vendor

RUN go mod download

COPY ./backend/ ./

RUN go mod tidy
RUN go build -o arbitrage-bot ./cmd/bot

CMD ["./arbitrage-bot"]
