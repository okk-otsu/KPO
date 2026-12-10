FROM golang:1.27-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/analysis
FROM alpine:3.23
RUN apk add --no-cache ca-certificates
COPY --from=build /out/server /usr/local/bin/server
USER 65532:65532
EXPOSE 8082
ENTRYPOINT ["server"]
