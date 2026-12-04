package shellyreceiver

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/open-telemetry/opentelemetry-collector-contrib/pkg/golden"
	"github.com/open-telemetry/opentelemetry-collector-contrib/pkg/pdatatest/pmetrictest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/component/componenttest"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/receiver/receivertest"

	"github.com/led0nk/shelly-receiver/receiver/shellyreceiver/internal/metadata"
)

func newMockDevice(t *testing.T) *httptest.Server {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case getDeviceInfoURL:
			body, err := os.ReadFile(filepath.Join("testdata", "fixtures", "getdeviceinfo.json"))
			if err != nil {
				t.Fatal(err)
			}
			w.WriteHeader(http.StatusOK)
			if _, err := w.Write(body); err != nil {
				t.Fatal(err)
			}
		case getStatusURL:
			body, err := os.ReadFile(filepath.Join("testdata", "fixtures", "getstatus.json"))
			if err != nil {
				t.Fatal(err)
			}
			w.WriteHeader(http.StatusOK)
			if _, err := w.Write(body); err != nil {
				t.Fatal(err)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	server := httptest.NewServer(handler)
	return server
}

func TestScraperScrape(t *testing.T) {
	server := newMockDevice(t)
	defer server.Close()

	cfg := createDefaultConfig().(*Config)
	device := &deviceConfig{}
	device.Endpoint = server.URL
	cfg.Devices = []*deviceConfig{device}

	scraper := newScraper(cfg, receivertest.NewNopSettings(metadata.Type))

	err := scraper.start(t.Context(), componenttest.NewNopHost())
	require.NoError(t, err)

	actual, err := scraper.scrape(t.Context())
	require.NoError(t, err)

	assert.Positive(t, actual.ResourceMetrics().Len())

	goldenPath := filepath.Join("testdata", "expected_metrics", "shelly_scrape.yaml")

	expected, err := golden.ReadMetrics(goldenPath)
	require.NoError(t, err)

	require.NoError(t, pmetrictest.CompareMetrics(expected, actual,
		pmetrictest.IgnoreTimestamp(),
		pmetrictest.IgnoreStartTimestamp(),
	))
}

func TestScraperScrapeDeviceDown(t *testing.T) {
	// device reachable, but the status endpoint is broken
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != getDeviceInfoURL {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		body, err := os.ReadFile(filepath.Join("testdata", "fixtures", "getdeviceinfo.json"))
		if err != nil {
			t.Fatal(err)
		}
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}))
	defer server.Close()

	cfg := createDefaultConfig().(*Config)
	device := &deviceConfig{}
	device.Endpoint = server.URL
	cfg.Devices = []*deviceConfig{device}

	scraper := newScraper(cfg, receivertest.NewNopSettings(metadata.Type))
	require.NoError(t, scraper.start(t.Context(), componenttest.NewNopHost()))

	actual, err := scraper.scrape(t.Context())
	require.Error(t, err)

	require.Equal(t, 1, actual.ResourceMetrics().Len())

	rm := actual.ResourceMetrics().At(0)
	require.Equal(t, 1, rm.ScopeMetrics().Len())

	foundUp := false
	for i := 0; i < rm.ScopeMetrics().At(0).Metrics().Len(); i++ {
		metric := rm.ScopeMetrics().At(0).Metrics().At(i)
		switch metric.Name() {
		case "shelly.device.up":
			require.Equal(t, pmetric.MetricTypeGauge, metric.Type())
			require.Equal(t, 1, metric.Gauge().DataPoints().Len())
			assert.Equal(t, int64(0), metric.Gauge().DataPoints().At(0).IntValue())
			foundUp = true
		case "shelly.switch.power",
			"shelly.switch.voltage",
			"shelly.switch.current",
			"shelly.switch.energy_total",
			"shelly.input.state",
			"shelly.wifi.rssi":
			t.Errorf("metric %s must not be emitted for a down device", metric.Name())
		}
	}
	assert.True(t, foundUp, "shelly.device.up must be present with value 0")
}

func TestScraperAliasAttribute(t *testing.T) {
	server := newMockDevice(t)
	defer server.Close()

	cfg := createDefaultConfig().(*Config)
	device := &deviceConfig{}
	device.Endpoint = server.URL
	device.Alias = "wall_rack_mount"
	cfg.Devices = []*deviceConfig{device}

	scraper := newScraper(cfg, receivertest.NewNopSettings(metadata.Type))
	require.NoError(t, scraper.start(t.Context(), componenttest.NewNopHost()))

	actual, err := scraper.scrape(t.Context())
	require.NoError(t, err)

	require.Positive(t, actual.ResourceMetrics().Len())
	metrics := actual.ResourceMetrics().At(0).ScopeMetrics().At(0).Metrics()

	found := false
	for i := 0; i < metrics.Len(); i++ {
		metric := metrics.At(i)
		if metric.Name() != "shelly.device.up" {
			continue
		}
		found = true
		dataPoints := metric.Gauge().DataPoints()
		require.Positive(t, dataPoints.Len())
		aliasAttr, ok := dataPoints.At(0).Attributes().Get("shelly.device.alias")
		assert.True(t, ok, "shelly.device.alias must be a datapoint attribute")
		assert.Equal(t, "wall_rack_mount", aliasAttr.Str())

		idAttr, ok := dataPoints.At(0).Attributes().Get("shelly.device.id")
		assert.True(t, ok, "shelly.device.id must be a datapoint attribute")
		assert.Equal(t, "shelly1pmg3-28372f3966a4", idAttr.Str())
	}
	assert.True(t, found, "shelly.device.up must be present")
}
