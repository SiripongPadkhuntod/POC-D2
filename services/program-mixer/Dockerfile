FROM golang:1.25-alpine AS builder
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /program-mixer ./cmd/api

FROM alpine:3.22
RUN apk add --no-cache chromium ca-certificates font-noto \
    && addgroup -S app \
    && adduser -S app -G app
USER app
COPY --from=builder /program-mixer /usr/local/bin/program-mixer
EXPOSE 8090
ENTRYPOINT ["program-mixer"]
