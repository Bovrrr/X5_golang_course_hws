# One Dockerfile for all services: SERVICE is the directory name in cmd/.
# Build stage: compile a static binary.
FROM golang:1.26-alpine AS build
ARG SERVICE
WORKDIR /src
# Dependencies are a separate layer and are cached until go.mod changes.
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./cmd/${SERVICE}

# Runtime stage: only the binary, no shell, no compiler, non-root user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/app /app
ENTRYPOINT ["/app"]
