# Build
FROM golang:1.22-alpine AS build
WORKDIR /app
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /twitch-top-clips ./cmd/server

# Run
FROM gcr.io/distroless/base-debian12
ENV PORT=8080
WORKDIR /srv
COPY --from=build /twitch-top-clips /usr/local/bin/twitch-top-clips
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/twitch-top-clips"]
