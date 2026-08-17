package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"

	"ejina-microgrid/internal/domain"
)

// Duration is a JSON-friendly time.Duration that accepts strings like "10m" or nanosecond numbers.
type Duration time.Duration

// UnmarshalJSON accepts a duration string or a nanosecond number.
func (d *Duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		v, err := time.ParseDuration(s)
		if err != nil {
			return fmt.Errorf("invalid duration %q: %w", s, err)
		}
		*d = Duration(v)
		return nil
	}
	var n float64
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*d = Duration(time.Duration(n))
	return nil
}

// MarshalJSON renders the duration as a string.
func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Duration(d).String())
}

// Std returns the underlying time.Duration.
func (d Duration) Std() time.Duration { return time.Duration(d) }

// Config holds all runtime configuration.
type Config struct {
	HTTPAddr               string                `json:"http_addr"`
	InitiateSLA            Duration              `json:"initiate_sla"`
	ReportSLA              Duration              `json:"report_sla"`
	Sync                   domain.SyncThresholds `json:"sync"`
	SOCShedThreshold       float64               `json:"soc_shed_threshold"`
	TempLimitC             float64               `json:"temp_limit_c"`
	SOCDrainPerTick        float64               `json:"soc_drain_per_tick"`
	StorageRatedKW         float64               `json:"storage_rated_kw"`
	TickSOCInterval        Duration              `json:"tick_soc_interval"`
	TickAlarmInterval      Duration              `json:"tick_alarm_interval"`
	TickInspectionInterval Duration              `json:"tick_inspection_interval"`
}

// Default returns production defaults.
func Default() Config {
	return Config{
		HTTPAddr:               ":56574",
		InitiateSLA:            Duration(10 * time.Minute),
		ReportSLA:              Duration(30 * time.Minute),
		Sync:                   domain.DefaultSyncThresholds(),
		SOCShedThreshold:       30.0,
		TempLimitC:             45.0,
		SOCDrainPerTick:        0.5,
		StorageRatedKW:         5000.0,
		TickSOCInterval:        Duration(time.Second),
		TickAlarmInterval:      Duration(time.Second),
		TickInspectionInterval: Duration(12 * time.Hour),
	}
}

// Load reads configuration from a JSON file (falling back to defaults when the file is absent)
// and then applies environment-variable overrides.
func Load(path string) (Config, error) {
	cfg := Default()
	if path != "" {
		data, err := os.ReadFile(path)
		if err == nil {
			if err := json.Unmarshal(data, &cfg); err != nil {
				return Config{}, fmt.Errorf("parse config %s: %w", path, err)
			}
		} else if !os.IsNotExist(err) {
			return Config{}, fmt.Errorf("read config %s: %w", path, err)
		}
	}
	applyEnv(&cfg)
	return cfg, nil
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("HTTP_ADDR"); v != "" {
		cfg.HTTPAddr = v
	}
	if v := os.Getenv("SOC_SHED_THRESHOLD"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			cfg.SOCShedThreshold = f
		}
	}
	if v := os.Getenv("TEMP_LIMIT_C"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			cfg.TempLimitC = f
		}
	}
	if v := os.Getenv("INITIATE_SLA"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.InitiateSLA = Duration(d)
		}
	}
}
