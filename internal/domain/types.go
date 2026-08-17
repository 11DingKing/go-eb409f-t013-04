package domain

import "time"

// Clock abstracts wall-clock time so domain state machines remain deterministic under test.
type Clock interface {
	Now() time.Time
}

// SystemClock reports the real wall clock.
type SystemClock struct{}

// Now returns the current wall-clock time.
func (SystemClock) Now() time.Time { return time.Now() }

// GridMode describes the microgrid's electrical relationship to the main grid.
type GridMode string

const (
	GridModeOnGrid  GridMode = "on_grid"
	GridModeOffGrid GridMode = "off_grid"
)

// LoadLevel classifies a served load by restoration priority.
type LoadLevel string

const (
	// LoadLevelCritical serves hospital, water supply and other protected loads; never shed.
	LoadLevelCritical  LoadLevel = "critical"
	LoadLevelPrimary   LoadLevel = "level_1"
	LoadLevelSecondary LoadLevel = "level_2"
	// LoadLevelTertiary is shed first when storage SOC drops below the protection threshold.
	LoadLevelTertiary LoadLevel = "level_3"
)

// LoadStatus reports whether a load is currently energised.
type LoadStatus string

const (
	LoadConnected LoadStatus = "connected"
	LoadShed      LoadStatus = "shed"
)

// Load is a served consumer inside the microgrid.
type Load struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Level  LoadLevel  `json:"level"`
	Status LoadStatus `json:"status"`
}

// SourceKind enumerates distributed generation sources.
type SourceKind string

const (
	SourceWind    SourceKind = "wind"
	SourcePV      SourceKind = "pv"
	SourceStorage SourceKind = "storage"
)

// SyncParams holds the three quantities measured at the point of common coupling
// during automatic synchronisation: frequency, voltage and phase angle.
type SyncParams struct {
	FrequencyHz     float64 `json:"frequency_hz"`
	IslandFreqHz    float64 `json:"island_freq_hz"`
	VoltageKV       float64 `json:"voltage_kv"`
	IslandVoltageKV float64 `json:"island_voltage_kv"`
	PhaseDiffDeg    float64 `json:"phase_diff_deg"`
}

// SyncThresholds defines the admissible tolerance for each synchronisation parameter.
type SyncThresholds struct {
	MaxFreqDeltaHz    float64 `json:"max_freq_delta_hz"`
	MaxVoltageDeltaKV float64 `json:"max_voltage_delta_kv"`
	MaxPhaseDiffDeg   float64 `json:"max_phase_diff_deg"`
}

// DefaultSyncThresholds returns production synchronisation tolerances.
func DefaultSyncThresholds() SyncThresholds {
	return SyncThresholds{
		MaxFreqDeltaHz:    0.1,
		MaxVoltageDeltaKV: 0.5,
		MaxPhaseDiffDeg:   15.0,
	}
}
