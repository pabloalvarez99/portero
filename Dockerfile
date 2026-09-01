FROM golang:1.23-bookworm AS build
WORKDIR /src
COPY . .
RUN go mod tidy && CGO_ENABLED=0 go build -o /out/api ./cmd/api && CGO_ENABLED=0 go build -o /out/edge ./cmd/edge && CGO_ENABLED=0 go build -o /out/worker ./cmd/worker

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/api /api
COPY --from=build /out/edge /edge
COPY --from=build /out/worker /worker
COPY migrations /migrations
COPY web /web
ENV MIGRATIONS_DIR=/migrations WEB_DIR=/web
ENTRYPOINT ["/api"]
