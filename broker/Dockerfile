# syntax=docker/dockerfile:1.7
FROM golang:1.22.12-bookworm AS build

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=unknown
WORKDIR /src

COPY broker/go.mod broker/go.sum ./broker/
RUN --mount=type=cache,target=/go/pkg/mod \
    cd broker && go mod download

COPY broker ./broker
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd broker && CGO_ENABLED=0 GOOS=linux go build \
      -trimpath \
      -ldflags="-s -w -X main.version=${VERSION}" \
      -o /out/teleclaw-broker ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=unknown
LABEL org.opencontainers.image.title="TeleClaw Broker" \
      org.opencontainers.image.description="Secure Kubernetes diagnostic gateway for AI agents" \
      org.opencontainers.image.source="https://github.com/sivagirish81/TeleClaw" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}" \
      org.opencontainers.image.created="${BUILD_DATE}" \
      org.opencontainers.image.licenses="MIT"

COPY --from=build --chown=65532:65532 /out/teleclaw-broker /teleclaw-broker
COPY --chown=65532:65532 broker/configs/broker.example.yaml /etc/teleclaw/config/broker.yaml
COPY --chown=65532:65532 runbooks /runbooks
ENV TELECLAW_BROKER_CONFIG=/etc/teleclaw/config/broker.yaml
WORKDIR /broker
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/teleclaw-broker"]
