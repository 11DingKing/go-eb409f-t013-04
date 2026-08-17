package domain

import (
	"errors"
	"testing"
	"time"
)

var baseTime = time.Date(2026, 8, 17, 12, 0, 0, 0, time.UTC)

func testLoads() []Load {
	return []Load{
		{ID: "hospital", Name: "Hospital", Level: LoadLevelCritical},
		{ID: "feeder-1", Name: "Feeder 1", Level: LoadLevelPrimary},
		{ID: "feeder-2", Name: "Feeder 2", Level: LoadLevelSecondary},
		{ID: "parks", Name: "Parks", Level: LoadLevelTertiary},
	}
}

func testStorage() *StorageUnit {
	return NewStorageUnit(90, 25, 5000, 45, 30)
}

func idlePlan() *BlackStartPlan {
	return NewBlackStartPlan("p1", 10*time.Minute, testStorage(), testLoads())
}

// islandedPlan returns a plan progressed to the islanded state with non-critical loads shed.
func islandedPlan() *BlackStartPlan {
	p := idlePlan()
	if err := p.Initiate(baseTime, baseTime.Add(5*time.Minute)); err != nil {
		panic(err)
	}
	if err := p.FormStorage(); err != nil {
		panic(err)
	}
	if err := p.FormIsland(); err != nil {
		panic(err)
	}
	return p
}

func TestBlackStartPlanLifecycle(t *testing.T) {
	p := idlePlan()
	if p.State != PlanIdle {
		t.Fatalf("initial state = %s, want idle", p.State)
	}
	if err := p.Initiate(baseTime, baseTime.Add(5*time.Minute)); err != nil {
		t.Fatalf("initiate: %v", err)
	}
	if p.State != PlanInitiated || p.GridMode != GridModeOffGrid {
		t.Fatalf("after initiate: state=%s grid=%s", p.State, p.GridMode)
	}
	if err := p.FormStorage(); err != nil {
		t.Fatalf("form storage: %v", err)
	}
	if p.State != PlanForming || p.Storage.State != StorageVoltageSource {
		t.Fatalf("after form storage: state=%s storage=%s", p.State, p.Storage.State)
	}
	if p.Sources[SourceWind] || p.Sources[SourcePV] {
		t.Fatalf("wind and PV should have exited MPPT")
	}
	if err := p.FormIsland(); err != nil {
		t.Fatalf("form island: %v", err)
	}
	if p.State != PlanIslanded {
		t.Fatalf("after form island: state=%s", p.State)
	}
	connected := p.ConnectedLoads()
	if len(connected) != 1 || connected[0].ID != "hospital" {
		t.Fatalf("connected loads = %v, want only hospital", connected)
	}
	if err := p.RestoreLoad("feeder-1"); err != nil {
		t.Fatalf("restore feeder-1: %v", err)
	}
	if p.State != PlanRestoring {
		t.Fatalf("after restore: state=%s", p.State)
	}
	if err := p.BeginReconnect(); err != nil {
		t.Fatalf("begin reconnect: %v", err)
	}
	if p.State != PlanReconnecting {
		t.Fatalf("after begin reconnect: state=%s", p.State)
	}
	if err := p.CompleteReconnect(baseTime.Add(1 * time.Hour)); err != nil {
		t.Fatalf("complete reconnect: %v", err)
	}
	if p.State != PlanCompleted || p.GridMode != GridModeOnGrid {
		t.Fatalf("after complete: state=%s grid=%s", p.State, p.GridMode)
	}
	if len(p.ConnectedLoads()) != 4 {
		t.Fatalf("after complete, connected loads = %d, want 4", len(p.ConnectedLoads()))
	}
}

func TestInitiateSLABreach(t *testing.T) {
	p := idlePlan()
	err := p.Initiate(baseTime, baseTime.Add(11*time.Minute))
	if !errors.Is(err, ErrSLABreach) {
		t.Fatalf("err = %v, want ErrSLABreach", err)
	}
	if p.State != PlanIdle {
		t.Fatalf("state should remain idle on breach, got %s", p.State)
	}
}

func TestInitiateInvalidTransition(t *testing.T) {
	p := islandedPlan()
	if err := p.Initiate(baseTime, baseTime.Add(1*time.Minute)); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v, want ErrInvalidTransition", err)
	}
}

func TestShedCriticalLoadRefused(t *testing.T) {
	p := islandedPlan()
	if err := p.ShedLoad("hospital"); !errors.Is(err, ErrCriticalLoad) {
		t.Fatalf("err = %v, want ErrCriticalLoad", err)
	}
}

func TestShedAlreadyShed(t *testing.T) {
	p := islandedPlan() // feeder-2 (secondary) is shed during island formation
	if err := p.ShedLoad("feeder-2"); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("err = %v, want ErrNotConnected", err)
	}
}

func TestRestoreUnknownLoad(t *testing.T) {
	p := islandedPlan()
	if err := p.RestoreLoad("nope"); !errors.Is(err, ErrUnknownLoad) {
		t.Fatalf("err = %v, want ErrUnknownLoad", err)
	}
}

func TestRestoreAlreadyConnected(t *testing.T) {
	p := islandedPlan() // hospital (critical) stays connected
	if err := p.RestoreLoad("hospital"); !errors.Is(err, ErrAlreadyConnected) {
		t.Fatalf("err = %v, want ErrAlreadyConnected", err)
	}
}

func TestRestoreTertiaryWhenSOCCritical(t *testing.T) {
	p := islandedPlan()
	p.Storage.SOC = 20 // below the 30 shed threshold
	if err := p.RestoreLoad("parks"); !errors.Is(err, ErrSOCInsufficient) {
		t.Fatalf("err = %v, want ErrSOCInsufficient", err)
	}
}

func TestRestoreWhileAlarmed(t *testing.T) {
	p := islandedPlan()
	p.Alarmed = true
	if err := p.RestoreLoad("feeder-1"); !errors.Is(err, ErrActiveAlarm) {
		t.Fatalf("err = %v, want ErrActiveAlarm", err)
	}
}

func TestPauseAndResume(t *testing.T) {
	p := islandedPlan()
	if err := p.RestoreLoad("feeder-1"); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if err := p.PauseAlarm(); err != nil {
		t.Fatalf("pause: %v", err)
	}
	if p.State != PlanPaused || !p.Alarmed {
		t.Fatalf("after pause: state=%s alarmed=%v", p.State, p.Alarmed)
	}
	p.Storage.TempC = 50 // still above the 45C limit
	if err := p.Resume(); !errors.Is(err, ErrActiveAlarm) {
		t.Fatalf("err = %v, want ErrActiveAlarm", err)
	}
	p.Storage.TempC = 30
	if err := p.Resume(); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if p.State != PlanRestoring || p.Alarmed {
		t.Fatalf("after resume: state=%s alarmed=%v", p.State, p.Alarmed)
	}
}

func TestBeginReconnectBlockedByAlarm(t *testing.T) {
	p := islandedPlan()
	p.Alarmed = true
	if err := p.BeginReconnect(); !errors.Is(err, ErrActiveAlarm) {
		t.Fatalf("err = %v, want ErrActiveAlarm", err)
	}
	p.Alarmed = false
	p.Storage.TempC = 50
	if err := p.BeginReconnect(); !errors.Is(err, ErrActiveAlarm) {
		t.Fatalf("err = %v, want ErrActiveAlarm for temp alarm", err)
	}
}

func TestFailReconnectReturnsToIsland(t *testing.T) {
	p := islandedPlan()
	if err := p.BeginReconnect(); err != nil {
		t.Fatalf("begin reconnect: %v", err)
	}
	if err := p.FailReconnect(); err != nil {
		t.Fatalf("fail reconnect: %v", err)
	}
	if p.State != PlanIslanded || p.GridMode != GridModeOffGrid {
		t.Fatalf("after fail reconnect: state=%s grid=%s", p.State, p.GridMode)
	}
}

func TestRestoreOrder(t *testing.T) {
	p := idlePlan()
	order := p.RestoreOrder()
	if len(order) != 4 {
		t.Fatalf("restore order length = %d, want 4", len(order))
	}
	if order[0] != "hospital" || order[len(order)-1] != "parks" {
		t.Fatalf("restore order = %v, want critical first and tertiary last", order)
	}
}

func TestFailAbortsFromAnyState(t *testing.T) {
	p := islandedPlan()
	p.Fail()
	if p.State != PlanFailed {
		t.Fatalf("state = %s, want failed", p.State)
	}
}
