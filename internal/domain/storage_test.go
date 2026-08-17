package domain

import (
	"errors"
	"testing"
)

func TestNewStorageUnitDefaults(t *testing.T) {
	s := NewStorageUnit(90, 25, 5000, 45, 30)
	if s.SOC != 90 || s.TempC != 25 || s.RatedPowerKW != 5000 {
		t.Fatalf("unexpected storage fields: %+v", s)
	}
	if s.State != StorageStandby {
		t.Fatalf("state = %s, want standby", s.State)
	}
}

func TestFormVoltageSource(t *testing.T) {
	s := NewStorageUnit(90, 25, 5000, 45, 30)
	if err := s.FormVoltageSource(); err != nil {
		t.Fatalf("form voltage source: %v", err)
	}
	if s.State != StorageVoltageSource {
		t.Fatalf("state = %s, want voltage_source", s.State)
	}
}

func TestFormVoltageSourceFaulted(t *testing.T) {
	s := NewStorageUnit(90, 25, 5000, 45, 30)
	s.State = StorageFaulted
	if err := s.FormVoltageSource(); !errors.Is(err, ErrStorageFaulted) {
		t.Fatalf("err = %v, want ErrStorageFaulted", err)
	}
}

func TestIsTempAlarm(t *testing.T) {
	s := NewStorageUnit(90, 45, 5000, 45, 30)
	if s.IsTempAlarm() {
		t.Fatalf("45C at limit should not alarm")
	}
	s.TempC = 46
	if !s.IsTempAlarm() {
		t.Fatalf("46C above limit should alarm")
	}
}

func TestIsSOCCritical(t *testing.T) {
	s := NewStorageUnit(30, 25, 5000, 45, 30)
	if s.IsSOCCritical() {
		t.Fatalf("30%% at threshold should not be critical")
	}
	s.SOC = 29
	if !s.IsSOCCritical() {
		t.Fatalf("29%% below threshold should be critical")
	}
}

func TestRecover(t *testing.T) {
	s := NewStorageUnit(90, 50, 5000, 45, 30)
	s.State = StorageFaulted
	s.Recover(30)
	if s.TempC != 30 || s.State != StorageVoltageSource {
		t.Fatalf("after recover: temp=%v state=%s", s.TempC, s.State)
	}
}
