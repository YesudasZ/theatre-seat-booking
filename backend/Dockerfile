# Build stage: has the Go compiler. Nothing from this stage is shipped except the binary.
FROM golang:1.27-alpine AS build
WORKDIR /src

# Copy only the two module files first. Docker caches each step, so the
# dependencies are downloaded again only when these files change, not on every
# edit of the source code.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# CGO_ENABLED=0 builds a pure Go binary that needs no C library at run time,
# so it does not depend on what the runtime image below has installed.
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server

# Runtime stage: a small image with only the binary, no compiler and no source code.
FROM alpine:3.24

# Run as an ordinary user, so a bug in the server cannot act as root inside the container.
# -D: do not assign a password. The user only runs the server and never logs in.
RUN adduser -D matinee
USER matinee

COPY --from=build /out/server /usr/local/bin/server

# EXPOSE only documents the port the API listens on inside the container.
# Publishing it to the host is done by "ports" in docker-compose.yml.
EXPOSE 8080

# Exec form (a JSON array, no shell in between): the server is the main process
# of the container, so it receives the SIGTERM of "docker compose stop" itself
# and can shut down cleanly.
ENTRYPOINT ["/usr/local/bin/server"]
