FROM docker.io/library/golang:1.26-alpine AS builder
WORKDIR /build

# ocb version and checksum: single source is the Makefile (OCB_VERSION /
# OCB_SHA256); CI passes them as build args via make print-*, the defaults
# below are only a local-build convenience
ARG OCB_VERSION=0.166.0
ARG OCB_SHA256=3f36e7dd204fd2c541cf1ef67babbb75d40a7bb8236223596717d0a9bcf364b8
RUN wget -qO /usr/local/bin/ocb \
      "https://github.com/open-telemetry/opentelemetry-collector-releases/releases/download/cmd%2Fbuilder%2Fv${OCB_VERSION}/ocb_${OCB_VERSION}_linux_amd64" \
 && echo "${OCB_SHA256}  /usr/local/bin/ocb" | sha256sum -c - \
 && chmod +x /usr/local/bin/ocb

COPY . .
RUN CGO_ENABLED=0 /usr/local/bin/ocb --config builder-config.yaml

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /build/dist/otelcol-shelly /otelcol-shelly
ENTRYPOINT ["/otelcol-shelly"]
