# syntax=docker/dockerfile:1
# AJudge v2: one static binary with the frontend embedded.
#   docker build -t ajudge .

FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY migrations/ migrations/
COPY web/embed.go web/noembed.go web/
COPY --from=web /src/web/dist web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -tags embedweb -ldflags "-s -w" -o /out/ajudge ./cmd/ajudge && \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/ajudge-import ./cmd/ajudge-import

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=go /out/ajudge /out/ajudge-import /usr/local/bin/
ENV HTTP_ADDR=:8080 LOG_FORMAT=json
EXPOSE 8080
USER nonroot:nonroot
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 CMD ["/usr/local/bin/ajudge", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/ajudge"]
