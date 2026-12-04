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
