FROM golang:1.25-alpine AS builder
WORKDIR /src
RUN apk add --no-cache build-base opus-dev opusfile-dev pkgconf
COPY go.mod ./
COPY go.sum ./
COPY . .
RUN CGO_ENABLED=1 GOOS=linux go test -tags libopus ./...
RUN CGO_ENABLED=1 GOOS=linux go build -tags libopus -trimpath -ldflags="-s -w" -o /program-mixer ./cmd/api

FROM alpine:3.22
RUN apk add --no-cache ca-certificates opus opusfile \
    && addgroup -S app \
    && adduser -S app -G app
USER app
COPY --from=builder /program-mixer /usr/local/bin/program-mixer
EXPOSE 8090
ENTRYPOINT ["program-mixer"]
