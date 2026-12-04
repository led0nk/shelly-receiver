# shelly-receiver

A receiver for the [OpenTelemetry Collector](https://github.com/open-telemetry/opentelemetry-collector)
that polls [Shelly](https://www.shelly.com/) Gen2+/Gen3 devices over their local
HTTP RPC (`Shelly.GetDeviceInfo`, `Shelly.GetStatus`) and turns the status
payload into OpenTelemetry metrics: switch power/voltage/current/frequency and
temperature, energy counters, input state, device uptime and RAM, WiFi RSSI,
and connection states.

One receiver instance can poll any number of devices (multiple households or
rooms, whatever the collector can reach on the network).

## Receiver config

```yaml
receivers:
  shelly:
    collection_interval: 30s
    devices:
      - endpoint: http://192.168.178.100:80   # device RPC endpoint (http/https)
        alias: wall_rack_mount                # optional human-readable name, becomes a metric label
        # username / password: optional HTTP basic auth (Shelly "restricted user")
```

`collection_interval` is provided by the collector's scraper controller and
defaults to 30s. Devices with a broken status endpoint stay visible on
dashboards: the receiver reports `shelly.device.up = 0` for them instead of
disappearing.

## Building the collector

The receiver is not a runnable binary on its own; it is compiled into a custom
collector via [ocb](https://github.com/open-telemetry/opentelemetry-collector/blob/main/cmd/builder/README.md),
which reads `builder-config.yaml` (binary name, collector version, included
components). Build it locally:

```bash
make install-tools   # pins ocb by version + sha256 into .tools/
make build-dist      # generates main.go and compiles dist/otelcol-shelly
```

## Deploying with the OpenTelemetry Collector operator

With the [opentelemetry-operator](https://github.com/open-telemetry/opentelemetry-operator)
installed, the collector runs as an `OpenTelemetryCollector` CR with this image:

```yaml
---
apiVersion: opentelemetry.io/v1beta1
kind: OpenTelemetryCollector
metadata:
  name: shelly
  namespace: energy
spec:
  mode: deployment
  image: ghcr.io/led0nk/shelly-receiver/otelcol-shelly:0.1.1   # pin a version in production
  replicas: 1
  managementState: managed
  networkPolicy:
    enabled: false
  config:
    receivers:
      shelly:
        collection_interval: 30s
        devices:
          - endpoint: http://192.168.178.100:80
            alias: wall_rack_mount
    exporters:
      otlp:
        endpoint: your.backend:4317
        tls:
          insecure: true
    service:
      pipelines:
        metrics:
          receivers: [shelly]
          exporters: [otlp]
```

## Metrics

The receiver emits 14 metrics. Metric naming and unit suffixes below follow the
usual OTLP-to-Prometheus rendering, so what you actually query depends slightly
on your backend. Every series carries  these datapoint attributes, rendered as
Prometheus labels:

- `shelly_component`: the device component, e.g. `switch:0`, `input:0`
- `shelly_device_alias`: the configured alias (`""` when unset)
- `shelly_device_id`: the device id from `GetDeviceInfo`

(`mac`, `model`, and `gen` travel as resource attributes; backends that honor
OTLP properly expose them via `target_info`.)

| OTel metric | Prometheus-rendered name | Type | Unit |
|---|---|---|---|
| `shelly.switch.power` | `shelly_switch_power_watts` | gauge | W |
| `shelly.switch.voltage` | `shelly_switch_voltage_volts` | gauge | V |
| `shelly.switch.current` | `shelly_switch_current_amperes` | gauge | A |
| `shelly.switch.frequency` | `shelly_switch_frequency_hertz` | gauge | Hz |
| `shelly.switch.temperature` | `shelly_switch_temperature_celsius` | gauge | Cel |
| `shelly.switch.output` | `shelly_switch_output_ratio` | gauge | 1 |
| `shelly.switch.energy_total` | `shelly_switch_energy_W_h_total` | counter | Wh |
| `shelly.switch.energy_returned_total` | `shelly_switch_energy_returned_W_h_total` | counter | Wh |
| `shelly.input.state` | `shelly_input_state_ratio` | gauge | 1 |
| `shelly.device.up` | `shelly_device_up_ratio` | gauge | 1 |
| `shelly.device.uptime` | `shelly_device_uptime_seconds` | gauge | s |
| `shelly.device.ram_free` | `shelly_device_ram_free_bytes` | gauge | By |
| `shelly.wifi.rssi` | `shelly_wifi_rssi_dB` | gauge | dB |
| `shelly.connected` | `shelly_connected_ratio` | gauge | 1 |
