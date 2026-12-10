FROM golang:1.27-alpine AS source
RUN apk add --no-cache git
WORKDIR /src

FROM source AS server-build
RUN git clone --depth 1 --branch RELEASE.2025-09-07T16-13-09Z https://github.com/minio/minio.git .
RUN CGO_ENABLED=0 go build -o /out/minio .

FROM source AS client-build
RUN git clone --depth 1 --branch RELEASE.2025-08-13T08-35-41Z https://github.com/minio/mc.git .
RUN CGO_ENABLED=0 go build -o /out/mc .

FROM alpine:3.23 AS server
RUN apk add --no-cache ca-certificates curl
COPY --from=server-build /out/minio /usr/local/bin/minio
ENTRYPOINT ["minio"]

FROM alpine:3.23 AS client
RUN apk add --no-cache ca-certificates
COPY --from=client-build /out/mc /usr/local/bin/mc
ENTRYPOINT ["mc"]
