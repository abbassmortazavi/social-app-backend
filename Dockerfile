FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server
#RUN go mod tidy && CGO_ENABLED=0 go build -o server .
# Run as a dedicated non-root user.
RUN useradd --system --uid 10001 --no-create-home auth
COPY --from=build /out/server /usr/local/bin/auth-server
USER 10001

ENV HOME=/tmp
EXPOSE 8085


HEALTHCHECK --interval=15s --timeout=3s --retries=3 \
    CMD wget --no-verbose --tries=1 -O /dev/null http://127.0.0.1:8085/healthz || exit 1

ENTRYPOINT ["/usr/local/bin/auth-server"]