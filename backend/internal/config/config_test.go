package config_test

import (
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/config"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("PLANTRY_PORT", "")
	t.Setenv("PLANTRY_DB_PATH", "")
	t.Setenv("PLANTRY_LOG_LEVEL", "")
	t.Setenv("PLANTRY_IMAGE_PATH", "")

	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, 8080, cfg.Port)
	assert.Equal(t, "/data/plantry.db", cfg.DBPath)
	assert.Equal(t, slog.LevelInfo, cfg.LogLevel)
	assert.Equal(t, "/data/images", cfg.ImagePath)
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("PLANTRY_PORT", "9090")
	t.Setenv("PLANTRY_DB_PATH", "/tmp/t.db")
	t.Setenv("PLANTRY_LOG_LEVEL", "debug")
	t.Setenv("PLANTRY_IMAGE_PATH", "/tmp/images")

	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, 9090, cfg.Port)
	assert.Equal(t, "/tmp/t.db", cfg.DBPath)
	assert.Equal(t, slog.LevelDebug, cfg.LogLevel)
	assert.Equal(t, "/tmp/images", cfg.ImagePath)
}

func TestLoadInvalidPort(t *testing.T) {
	t.Setenv("PLANTRY_PORT", "abc")
	_, err := config.Load()
	assert.Error(t, err)
}

func TestLoadDevMode(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"", false},
		{"1", true},
		{"true", true},
		{"TRUE", true},
		{"on", true},
		{"0", false},
		{"false", false},
		{"off", false},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			t.Setenv("PLANTRY_DEV_MODE", c.in)
			cfg, err := config.Load()
			require.NoError(t, err)
			assert.Equal(t, c.want, cfg.DevMode)
		})
	}
}

func TestLoadDevModeInvalid(t *testing.T) {
	t.Setenv("PLANTRY_DEV_MODE", "bogus")
	_, err := config.Load()
	assert.Error(t, err)
}

func TestLoadOFFDisabled(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"", false},
		{"1", true},
		{"true", true},
		{"0", false},
		{"false", false},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			t.Setenv("PLANTRY_OFF_DISABLED", c.in)
			cfg, err := config.Load()
			require.NoError(t, err)
			assert.Equal(t, c.want, cfg.OFFDisabled)
		})
	}
}

func TestLoadOFFDisabledInvalid(t *testing.T) {
	t.Setenv("PLANTRY_OFF_DISABLED", "bogus")
	_, err := config.Load()
	assert.Error(t, err)
}

func TestLoadPhotoSearchURL(t *testing.T) {
	t.Setenv("PLANTRY_PHOTO_SEARCH_URL", "http://searxng:8080")
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, "http://searxng:8080", cfg.PhotoSearchURL)

	for _, v := range []string{"searxng:8080", "ftp://searxng", "http://"} {
		t.Setenv("PLANTRY_PHOTO_SEARCH_URL", v)
		_, err := config.Load()
		assert.ErrorContains(t, err, "PLANTRY_PHOTO_SEARCH_URL", v)
	}
}

func TestLoadDevClock(t *testing.T) {
	t.Setenv("PLANTRY_DEV_MODE", "1")
	t.Setenv("PLANTRY_DEV_CLOCK", "2031-03-01")
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, time.Date(2031, 3, 1, 8, 0, 0, 0, time.UTC), cfg.DevClock)
}

func TestLoadDevClockRefusedOutsideDevMode(t *testing.T) {
	t.Setenv("PLANTRY_DEV_MODE", "")
	t.Setenv("PLANTRY_DEV_CLOCK", "2031-03-01")
	_, err := config.Load()
	assert.ErrorContains(t, err, "PLANTRY_DEV_MODE")
}

func TestLoadDevClockInvalid(t *testing.T) {
	t.Setenv("PLANTRY_DEV_MODE", "1")
	t.Setenv("PLANTRY_DEV_CLOCK", "soon")
	_, err := config.Load()
	assert.Error(t, err)
}

func TestLoadTrustedOrigins(t *testing.T) {
	t.Setenv("PLANTRY_TRUSTED_ORIGINS", "https://plantry.example.com, http://192.168.1.5:8080,")
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, []string{"https://plantry.example.com", "http://192.168.1.5:8080"}, cfg.TrustedOrigins)
}

func TestLoadTrustedOriginsInvalid(t *testing.T) {
	for _, v := range []string{"plantry.example.com", "https://plantry.example.com/app", "*", "https://a.example,nonsense"} {
		t.Run(v, func(t *testing.T) {
			t.Setenv("PLANTRY_TRUSTED_ORIGINS", v)
			_, err := config.Load()
			assert.ErrorContains(t, err, "PLANTRY_TRUSTED_ORIGINS")
		})
	}
}
