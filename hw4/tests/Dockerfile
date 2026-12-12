FROM golang:1.27-alpine
RUN apk add --no-cache gcc musl-dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY events events
COPY platform platform
COPY tests tests
CMD ["go","test","-race","-count=1","-v","./..."]
