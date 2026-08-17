package domain

import (
	"errors"
	"testing"
)

func okParams() SyncParams {
	return SyncParams{
		FrequencyHz:     50.0,
		IslandFreqHz:    50.0,
		VoltageKV:       10.0,
		IslandVoltageKV: 10.0,
		PhaseDiffDeg:    0,
	}
}

func TestSyncAllowedOK(t *testing.T) {
	if err := SyncAllowed(okParams(), DefaultSyncThresholds()); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
}

func TestSyncAllowedFrequencyOutOfRange(t *testing.T) {
	p := okParams()
	p.IslandFreqHz = 50.3 // delta 0.3 > 0.1
	if err := SyncAllowed(p, DefaultSyncThresholds()); !errors.Is(err, ErrSyncOutOfRange) {
		t.Fatalf("err = %v, want ErrSyncOutOfRange", err)
	}
}

func TestSyncAllowedVoltageOutOfRange(t *testing.T) {
	p := okParams()
	p.IslandVoltageKV = 11.0 // delta 1.0 > 0.5
	if err := SyncAllowed(p, DefaultSyncThresholds()); !errors.Is(err, ErrSyncOutOfRange) {
		t.Fatalf("err = %v, want ErrSyncOutOfRange", err)
	}
}

func TestSyncAllowedPhaseOutOfRange(t *testing.T) {
	p := okParams()
	p.PhaseDiffDeg = 20 // > 15
	if err := SyncAllowed(p, DefaultSyncThresholds()); !errors.Is(err, ErrSyncOutOfRange) {
		t.Fatalf("err = %v, want ErrSyncOutOfRange", err)
	}
}
