# syntax=docker/dockerfile:1

# Build stage: compile the static binary with Go 1.26 (matches go.mod).
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/ejina-server ./cmd/ejina-server

# Runtime stage: minimal non-root image.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ejina-server /ejina-server
# The service listens on :56574 (see config.Default -> HTTPAddr).
EXPOSE 56574
ENTRYPOINT ["/ejina-server"]
