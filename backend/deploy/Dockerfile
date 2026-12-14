FROM golang:1.25-alpine AS source
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/cmd ./cmd
COPY backend/internal ./internal
COPY backend/migrations ./migrations
ENV CGO_ENABLED=0

FROM source AS build
RUN --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -o /bin/firewood ./cmd/service && go build -trimpath -o /bin/worker ./cmd/worker

FROM alpine:3.21
WORKDIR /app
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /bin/firewood /bin/worker /app/
COPY backend/migrations ./migrations
COPY frontend/public/images/*.jpg ./seed/
ENV SEED_DIR=/app/seed
USER 65532:65532
EXPOSE 8080
CMD ["/app/firewood"]
