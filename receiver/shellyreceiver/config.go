package shellyreceiver

import (
	"errors"
	"fmt"
	"net/url"

	"github.com/led0nk/shelly-receiver/receiver/shellyreceiver/internal/metadata"
	"go.opentelemetry.io/collector/config/confighttp"
	"go.opentelemetry.io/collector/config/configopaque"
	"go.opentelemetry.io/collector/confmap"
	"go.opentelemetry.io/collector/scraper/scraperhelper"
	"go.uber.org/multierr"
)

var (
	errMissingEndpoint = errors.New("missing receiver endpoint from config")
	errIncompleteAuth  = errors.New("username and password must be set together")
	errNoDevices       = errors.New("at least one device must be configured")
)

type Config struct {
	scraperhelper.ControllerConfig `mapstructure:",squash"`
	metadata.MetricsBuilderConfig  `mapstructure:",squash"`
	Devices                        []*deviceConfig `mapstructure:"devices"`

	_ struct{}
}

type deviceConfig struct {
	confighttp.ClientConfig `mapstructure:",squash"`

	Username string              `mapstructure:"username"`
	Password configopaque.String `mapstructure:"password"`
	Alias    string              `mapstructure:"alias"`

	_ struct{}
}

// Validate the configuration passed through the OTEL config.yaml.
func (cfg *Config) Validate() error {
	var errs error

	if len(cfg.Devices) == 0 {
		errs = multierr.Append(errs, errNoDevices)
	}

	for _, device := range cfg.Devices {
		err := device.Validate()
		errs = multierr.Append(errs, err)
	}

	return errs
}

// Validate the device-configuration passed through the config.
func (cfg *deviceConfig) Validate() error {
	var errs error

	if cfg.ClientConfig.Endpoint == "" {
		errs = multierr.Append(errs, errMissingEndpoint)
	}

	_, err := url.ParseRequestURI(cfg.ClientConfig.Endpoint)
	if err != nil {
		errs = multierr.Append(errs, fmt.Errorf("invalid endpoint %q: %w", cfg.ClientConfig.Endpoint, err))
	}

	// XOR: cover if either username or password is missing
	authIncomplete := (cfg.Username != "") != (cfg.Password != "")

	if authIncomplete {
		errs = multierr.Append(errs, errIncompleteAuth)
	}

	return errs
}

// Unmarshal a config.Parser into the deviceConfig struct.
func (cfg *deviceConfig) Unmarshal(conf *confmap.Conf) error {
	if conf == nil {
		return nil
	}
	cfg.ClientConfig = confighttp.NewDefaultClientConfig()
	return conf.Unmarshal(cfg)
}
