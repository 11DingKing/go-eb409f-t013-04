package domain

import "errors"

// StorageState enumerates the operating mode of the grid-forming storage station.
type StorageState string

const (
	StorageStandby       StorageState = "standby"
	StorageVoltageSource StorageState = "voltage_source" // grid-forming, provides reference voltage
	StorageFaulted       StorageState = "faulted"
)

// ErrStorageFaulted is returned when an operation is attempted on a faulted storage unit.
var ErrStorageFaulted = errors.New("storage unit faulted")

// StorageUnit models the battery energy storage station that black-starts the microgrid.
// All fields are accessed under the owning plan's lock so that multi-step plan transitions
// remain atomic; the unit itself is not independently locked.
type StorageUnit struct {
	SOC              float64      `json:"soc"`    // state of charge, 0-100 percent
	TempC            float64      `json:"temp_c"` // battery compartment temperature
	State            StorageState `json:"state"`
	RatedPowerKW     float64      `json:"rated_power_kw"`
	TempLimitC       float64      `json:"temp_limit_c"`       // over-temperature alarm threshold
	SOCShedThreshold float64      `json:"soc_shed_threshold"` // shed tertiary loads when SOC falls below this
}

// NewStorageUnit constructs a storage unit in standby.
func NewStorageUnit(soc, tempC, ratedKW, tempLimitC, socShed float64) *StorageUnit {
	return &StorageUnit{
		SOC:              soc,
		TempC:            tempC,
		State:            StorageStandby,
		RatedPowerKW:     ratedKW,
		TempLimitC:       tempLimitC,
		SOCShedThreshold: socShed,
	}
}

// FormVoltageSource transitions the unit into grid-forming voltage-source mode, providing the
// reference voltage that black-starts the island.
func (s *StorageUnit) FormVoltageSource() error {
	if s.State == StorageFaulted {
		return ErrStorageFaulted
	}
	s.State = StorageVoltageSource
	return nil
}

// IsTempAlarm reports whether the compartment temperature exceeds the alarm threshold.
func (s *StorageUnit) IsTempAlarm() bool { return s.TempC > s.TempLimitC }

// IsSOCCritical reports whether SOC has fallen below the load-shed threshold.
func (s *StorageUnit) IsSOCCritical() bool { return s.SOC < s.SOCShedThreshold }

// Recover marks the unit as fit to resume supplying rated power after maintenance.
func (s *StorageUnit) Recover(tempC float64) {
	s.TempC = tempC
	s.State = StorageVoltageSource
}
