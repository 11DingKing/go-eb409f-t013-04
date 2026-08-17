package domain

import (
	"errors"
	"fmt"
	"math"
)

// ErrSyncOutOfRange is returned when measured point-of-common-coupling parameters exceed the
// configured synchronisation tolerances.
var ErrSyncOutOfRange = errors.New("synchronisation parameters out of range")

// SyncAllowed verifies that the synchroniser measurements fall within the admissible
// tolerances before the synchronising switch may be closed. Frequency, voltage and phase
// angle are each compared between the island and the main grid at the point of common
// coupling.
func SyncAllowed(p SyncParams, t SyncThresholds) error {
	if delta := math.Abs(p.FrequencyHz - p.IslandFreqHz); delta > t.MaxFreqDeltaHz {
		return fmt.Errorf("%w: frequency delta %.3f Hz exceeds %.3f Hz", ErrSyncOutOfRange, delta, t.MaxFreqDeltaHz)
	}
	if delta := math.Abs(p.VoltageKV - p.IslandVoltageKV); delta > t.MaxVoltageDeltaKV {
		return fmt.Errorf("%w: voltage delta %.3f kV exceeds %.3f kV", ErrSyncOutOfRange, delta, t.MaxVoltageDeltaKV)
	}
	if delta := math.Abs(p.PhaseDiffDeg); delta > t.MaxPhaseDiffDeg {
		return fmt.Errorf("%w: phase difference %.3f deg exceeds %.3f deg", ErrSyncOutOfRange, delta, t.MaxPhaseDiffDeg)
	}
	return nil
}
