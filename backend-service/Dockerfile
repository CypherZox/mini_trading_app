# syntax=docker/dockerfile:1

# Build stage: a static binary (no cgo), so the runtime image needs no C library.
FROM golang:1.27-alpine AS build
WORKDIR /src

# Dependencies first, so code changes don't re-download modules.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./services/trading/cmd/server

# Runtime stage: distroless static ships CA certificates (Alpaca is HTTPS/WSS) and a non-root user.
# Time zones (time/tzdata) and SQL migrations are embedded in the binary, so nothing else is copied.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /server
USER nonroot:nonroot
# The server listens on $PORT (Railway sets it); 8080 is the local default.
EXPOSE 8080
ENTRYPOINT ["/server"]
