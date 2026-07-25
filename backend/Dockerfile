# ---- build stage ------------------------------------------------------------
FROM golang:1.26-alpine AS build
WORKDIR /src

# Cache module downloads.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/api  ./cmd/api \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/seed ./cmd/seed

# ---- test stage -------------------------------------------------------------
# Reuses the build stage so the module cache is already warm: `make test` needs
# no network and no Go toolchain on the host.
FROM build AS test
CMD ["go", "test", "./..."]

# ---- runtime stage ----------------------------------------------------------
FROM alpine:3.20
RUN apk add --no-cache ffmpeg ca-certificates tzdata \
 && adduser -D -u 10001 darf
WORKDIR /app
COPY --from=build /out/api  /app/api
COPY --from=build /out/seed /app/seed
USER darf
EXPOSE 8080
ENTRYPOINT ["/app/api"]
