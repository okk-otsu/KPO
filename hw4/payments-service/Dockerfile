FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY events events
COPY platform platform
COPY payments-service/ payments-service/
WORKDIR /src/payments-service
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /service ./cmd

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 app
COPY --from=build /service /usr/local/bin/service
COPY payments-service/migrations /migrations
USER app
EXPOSE 8080
CMD ["service"]
