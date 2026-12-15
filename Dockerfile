# syntax=docker/dockerfile:1
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/csvscope ./cmd/csvscope

FROM alpine:3.25
RUN adduser -D -H -u 10001 csvscope
COPY --from=build /out/csvscope /usr/local/bin/csvscope
COPY testdata/customers.csv testdata/rules.json /data/
USER csvscope
EXPOSE 7880
# Inside the container the dashboard must listen on all interfaces; publish
# the port on the host loopback only (see deploy/docker-compose.yml).
ENTRYPOINT ["csvscope"]
CMD ["serve", "-rules", "/data/rules.json", "-addr", "0.0.0.0:7880", "-allow-remote", "/data/customers.csv"]
