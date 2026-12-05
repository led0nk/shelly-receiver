FROM docker.io/library/golang:1.27-alpine AS builder
WORKDIR /build

# ocb (and the other repo tools) come from the go.mod tool directives, so
# builder version and checksum follow go.sum
COPY go.mod go.sum ./
RUN go install tool
COPY . .
RUN CGO_ENABLED=0 /go/bin/builder --config builder-config.yaml

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /build/dist/otelcol-shelly /otelcol-shelly
ENTRYPOINT ["/otelcol-shelly"]
