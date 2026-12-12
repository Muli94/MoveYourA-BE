# syntax=docker/dockerfile:1

FROM golang:1.27.5 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/api ./cmd/api

# goose from tools.mod, with only the PostgreSQL driver, for the one-shot migrate service.
FROM golang:1.27.5 AS goose
WORKDIR /src
COPY go.mod tools.mod tools.sum ./
RUN CGO_ENABLED=0 go build -modfile=tools.mod -trimpath -ldflags "-s -w" \
      -tags "no_clickhouse no_libsql no_mssql no_mysql no_sqlite3 no_vertica no_ydb" \
      -o /out/goose github.com/pressly/goose/v3/cmd/goose

FROM gcr.io/distroless/static-debian13:nonroot AS migrate
COPY --from=goose /out/goose /goose
COPY migrations/*.sql /migrations/
USER nonroot:nonroot
ENTRYPOINT ["/goose", "-dir", "/migrations"]

FROM gcr.io/distroless/static-debian13:nonroot AS runtime
COPY --from=build /out/api /api
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/api"]
