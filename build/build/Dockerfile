ARG BASE_IMAGE=golang:1.24-alpine3.22
FROM $BASE_IMAGE

WORKDIR /build

COPY src src
COPY go.mod go.mod
COPY go.sum go.sum

RUN apk add --update gcc musl-dev
RUN mkdir -p bin && go mod tidy
RUN env GOOS=linux GOARCH=amd64 CGO_ENABLED=1 go build -tags "linux" -ldflags "-s -w -buildid=" -trimpath -o bin/faas-operator src/main.go

FROM alpine:3.22

COPY --from=0 /build/bin/faas-operator /bin/faas-operator

# Use non-root user
RUN mkdir -p /home/app &&\
    addgroup -S app &&\
    adduser -S app -G app &&\
    chown -R app:app /home/app &&\
    chmod 777 /home/app

USER app

EXPOSE 8080
CMD ["/bin/faas-operator"]
