package shellyreceiver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/receiver"
	"go.uber.org/multierr"

	"github.com/led0nk/shelly-receiver/receiver/shellyreceiver/internal/metadata"
)

const (
	getDeviceInfoURL = "/rpc/Shelly.GetDeviceInfo"
	getStatusURL     = "/rpc/Shelly.GetStatus"

	componentSwitch0 = "switch:0"
	componentInput0  = "input:0"

	interfaceCloud = "cloud"
	interfaceMqtt  = "mqtt"
	interfaceWs    = "ws"
)

type shellyScraper struct {
	devices  []*shellyDevice
	settings component.TelemetrySettings
	mb       *metadata.MetricsBuilder

	_ struct{}
}

type shellyDevice struct {
	cfg    *deviceConfig
	client *http.Client

	id    string
	mac   string
	model string
	gen   int

	resource pcommon.Resource

	_ struct{}
}

// deviceInfo is what Start asks the device for (Shelly.GetDeviceInfo).
type deviceInfo struct {
	ID    string `json:"id"`
	Mac   string `json:"mac"`
	Model string `json:"model"`
	Gen   int    `json:"gen"`
}

// statusPayload is what Scrape asks the device for (Shelly.GetStatus).
type statusPayload struct {
	Input0  *inputStatus  `json:"input:0"`
	Switch0 *switchStatus `json:"switch:0"`

	Sys struct {
		Uptime  int64 `json:"uptime"`
		RAMFree int64 `json:"ram_free"`
	} `json:"sys"`

	Wifi struct {
		Rssi int `json:"rssi"`
	} `json:"wifi"`

	Cloud struct {
		Connected bool `json:"connected"`
	} `json:"cloud"`
	Mqtt struct {
		Connected bool `json:"connected"`
	} `json:"mqtt"`
	Ws struct {
		Connected bool `json:"connected"`
	} `json:"ws"`
}

// switchStatus is the deepest leaf of the payload.
type switchStatus struct {
	Output  bool    `json:"output"`
	Apower  float64 `json:"apower"`
	Voltage float64 `json:"voltage"`
	Current float64 `json:"current"`
	Freq    float64 `json:"freq"`

	Aenergy struct {
		Total    float64   `json:"total"`
		ByMinute []float64 `json:"by_minute"`
		MinuteTs int64     `json:"minute_ts"`
	} `json:"aenergy"`

	RetAenergy struct {
		Total float64 `json:"total"`
	} `json:"ret_aenergy"`

	Temperature struct {
		Tc float64 `json:"tC"`
	} `json:"temperature"`
}

type inputStatus struct {
	State bool `json:"state"`
}

func newScraper(cfg *Config, settings receiver.Settings) *shellyScraper {
	devices := make([]*shellyDevice, 0, len(cfg.Devices))

	// build shellyDevice per shellyConfig
	for _, device := range cfg.Devices {
		devices = append(devices, &shellyDevice{cfg: device})
	}

	return &shellyScraper{
		devices:  devices,
		settings: settings.TelemetrySettings,
		mb: metadata.NewMetricsBuilder(
			cfg.MetricsBuilderConfig,
			settings,
		),
	}
}

func (s *shellyScraper) start(ctx context.Context, host component.Host) error {
	var (
		errs error
		err  error
	)

	for _, device := range s.devices {
		device.client, err = device.cfg.ToClient(ctx, host.GetExtensions(), s.settings)
		if err != nil {
			errs = multierr.Append(errs, err)
			continue
		}

		resp, err := doRequest(ctx, device, getDeviceInfoURL)
		if err != nil {
			errs = multierr.Append(errs, err)
			continue
		}

		defer func() {
			if closeErr := resp.Body.Close(); closeErr != nil {
				errs = multierr.Append(errs, closeErr)
			}
		}()

		var info deviceInfo
		if err = json.NewDecoder(resp.Body).Decode(&info); err != nil {
			errs = multierr.Append(errs, err)
			continue
		}

		device.id = info.ID
		device.mac = info.Mac
		device.model = info.Model
		device.gen = info.Gen

		rb := s.mb.NewResourceBuilder()
		// provenance only; alias and id travel as datapoint attributes so
		// Prometheus sees them as series labels
		rb.SetShellyDeviceMac(info.Mac)
		rb.SetShellyDeviceModel(info.Model)
		rb.SetShellyDeviceGen(int64(info.Gen))

		device.resource = rb.Emit()
	}

	return errs
}

func (s *shellyScraper) scrape(ctx context.Context) (pmetric.Metrics, error) {
	var errs error
	ts := pcommon.NewTimestampFromTime(time.Now())

	for _, device := range s.devices {
		alias := device.cfg.Alias

		resp, err := doRequest(ctx, device, getStatusURL)
		if err != nil {
			s.mb.RecordShellyDeviceUpDataPoint(ts, 0, alias, device.id)
			s.mb.EmitForResource(metadata.WithResource(device.resource))
			errs = multierr.Append(errs, err)
			continue
		}

		defer func() {
			if closeErr := resp.Body.Close(); closeErr != nil {
				errs = multierr.Append(errs, closeErr)
			}
		}()

		var payload statusPayload
		err = json.NewDecoder(resp.Body).Decode(&payload)
		if err != nil {
			s.mb.RecordShellyDeviceUpDataPoint(ts, 0, alias, device.id)
			s.mb.EmitForResource(metadata.WithResource(device.resource))
			errs = multierr.Append(errs, err)
			continue
		}

		s.mb.RecordShellyDeviceUpDataPoint(ts, 1, alias, device.id)

		if payload.Switch0 != nil {
			sw := payload.Switch0
			s.mb.RecordShellySwitchPowerDataPoint(ts, sw.Apower, componentSwitch0, alias, device.id)
			s.mb.RecordShellySwitchVoltageDataPoint(ts, sw.Voltage, componentSwitch0, alias, device.id)
			s.mb.RecordShellySwitchCurrentDataPoint(ts, sw.Current, componentSwitch0, alias, device.id)
			s.mb.RecordShellySwitchFrequencyDataPoint(ts, sw.Freq, componentSwitch0, alias, device.id)
			s.mb.RecordShellySwitchTemperatureDataPoint(ts, sw.Temperature.Tc, componentSwitch0, alias, device.id)
			s.mb.RecordShellySwitchEnergyTotalDataPoint(ts, sw.Aenergy.Total, componentSwitch0, alias, device.id)
			s.mb.RecordShellySwitchEnergyReturnedTotalDataPoint(ts, sw.RetAenergy.Total, componentSwitch0, alias, device.id)
			s.mb.RecordShellySwitchOutputDataPoint(ts, boolToInt64(sw.Output), componentSwitch0, alias, device.id)
		}
		s.mb.RecordShellyDeviceUptimeDataPoint(ts, payload.Sys.Uptime, alias, device.id)
		s.mb.RecordShellyDeviceRAMFreeDataPoint(ts, payload.Sys.RAMFree, alias, device.id)
		s.mb.RecordShellyWifiRssiDataPoint(ts, int64(payload.Wifi.Rssi), alias, device.id)

		s.mb.RecordShellyConnectedDataPoint(ts, boolToInt64(payload.Cloud.Connected), alias, device.id, interfaceCloud)
		s.mb.RecordShellyConnectedDataPoint(ts, boolToInt64(payload.Mqtt.Connected), alias, device.id, interfaceMqtt)
		s.mb.RecordShellyConnectedDataPoint(ts, boolToInt64(payload.Ws.Connected), alias, device.id, interfaceWs)

		if payload.Input0 != nil {
			s.mb.RecordShellyInputStateDataPoint(ts, boolToInt64(payload.Input0.State), componentInput0, alias, device.id)
		}

		s.mb.EmitForResource(metadata.WithResource(device.resource))
	}
	return s.mb.Emit(), errs
}

func doRequest(
	ctx context.Context,
	device *shellyDevice,
	path string,
) (*http.Response, error) {
	url := device.cfg.Endpoint + path

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		url,
		http.NoBody,
	)
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", url, err)
	}

	if device.cfg.Username != "" {
		req.SetBasicAuth(device.cfg.Username, string(device.cfg.Password))
	}

	resp, err := device.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", url, err)
	}

	if resp.StatusCode != http.StatusOK {
		if err := resp.Body.Close(); err != nil {
			return nil, fmt.Errorf("request %s: %w", url, err)
		}
		return nil, fmt.Errorf("unexpected status %d from %s", resp.StatusCode, url)
	}

	return resp, nil
}

func boolToInt64(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
