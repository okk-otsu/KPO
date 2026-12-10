FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/file-store ./cmd/file-store

FROM alpine:3.23
RUN apk add --no-cache ca-certificates
COPY --from=build /out/file-store /usr/local/bin/file-store
USER 65532:65532
EXPOSE 8081
ENTRYPOINT ["file-store"]
