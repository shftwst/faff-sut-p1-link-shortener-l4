# syntax=docker/dockerfile:1

# --- build stage -----------------------------------------------------------
FROM golang:1.22 AS build
WORKDIR /src

# Cache module downloads separately from the source.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Static binary (CGO disabled) so it runs in a distroless/static final image.
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /api ./cmd/api

# --- final stage -----------------------------------------------------------
# distroless/static has no shell and no curl — hence the binary's own
# -healthcheck mode is the compose probe.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /api /api
EXPOSE 8080
ENTRYPOINT ["/api"]
