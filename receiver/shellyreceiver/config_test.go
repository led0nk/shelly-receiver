package shellyreceiver

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestConfigValidate(t *testing.T) {
	testCases := []struct {
		desc     string
		edit     func(cfg *Config)
		expected error
	}{
		{
			desc:     "no devices",
			edit:     func(_ *Config) {},
			expected: errNoDevices,
		},
		{
			desc: "device without endpoint",
			edit: func(cfg *Config) {
				cfg.Devices = []*deviceConfig{{}}
			},
			expected: errMissingEndpoint,
		},
		{
			desc: "username without password",
			edit: func(cfg *Config) {
				cfg.Devices = []*deviceConfig{{
					Username: "user",
				}}
			},
			expected: errIncompleteAuth,
		},
		{
			desc: "password without username",
			edit: func(cfg *Config) {
				cfg.Devices = []*deviceConfig{{
					Password: "pass",
				}}
			},
			expected: errIncompleteAuth,
		},
		{
			desc: "valid auth and endpoint",
			edit: func(cfg *Config) {
				device := &deviceConfig{
					Username: "user",
					Password: "pass",
				}
				device.Endpoint = "http://shelly.local"
				cfg.Devices = []*deviceConfig{device}
			},
			expected: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			cfg := createDefaultConfig().(*Config)
			tc.edit(cfg)

			err := cfg.Validate()
			if tc.expected == nil {
				assert.NoError(t, err)
				return
			}
			assert.True(t, errors.Is(err, tc.expected),
				"expected error %v, got: %v", tc.expected, err)
		})
	}
}
