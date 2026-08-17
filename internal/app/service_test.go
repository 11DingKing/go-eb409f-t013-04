package app

import (
	"errors"
	"testing"
	"time"

	"ejina-microgrid/internal/config"
	"ejina-microgrid/internal/domain"
	"ejina-microgrid/internal/store"
)

var svcBase = time.Date(2026, 8, 17, 12, 0, 0, 0, time.UTC)

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time          { return c.t }
func (c *fakeClock) Advance(d time.Duration) { c.t = c.t.Add(d) }

func newService() (*Service, *fakeClock) {
	clk := &fakeClock{t: svcBase}
	return NewService(store.New(), config.Default(), clk), clk
}

func mustDo(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
func mustCreate(t *testing.T, svc *Service, id string, soc float64) {
	t.Helper()
	_, err := svc.CreatePlan(CreatePlanRequest{ID: id, SOC: soc, TempC: 25, Loads: svcLoads()})
	mustDo(t, err)
}

func svcLoads() []domain.Load {
	return []domain.Load{
		{ID: "hospital", Name: "Hospital", Level: domain.LoadLevelCritical},
		{ID: "feeder-1", Name: "Feeder 1", Level: domain.LoadLevelPrimary},
		{ID: "feeder-2", Name: "Feeder 2", Level: domain.LoadLevelSecondary},
		{ID: "parks", Name: "Parks", Level: domain.LoadLevelTertiary},
	}
}

func TestServiceCreatePlan(t *testing.T) {
	svc, _ := newService()
	p, err := svc.CreatePlan(CreatePlanRequest{ID: "p1", SOC: 90, TempC: 25, Loads: svcLoads()})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if p.ID != "p1" || p.State != domain.PlanIdle {
		t.Fatalf("plan = %+v", p)
	}
	got, err := svc.GetPlan("p1")
	if err != nil || got.ID != "p1" {
		t.Fatalf("get plan: %v", err)
	}
	if _, err := svc.CreatePlan(CreatePlanRequest{ID: "p1", SOC: 90, Loads: svcLoads()}); !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v, want ErrConflict", err)
	}
	if _, err := svc.CreatePlan(CreatePlanRequest{SOC: 90, Loads: svcLoads()}); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("err = %v, want ErrBadRequest", err)
	}
}

func TestServiceLifecycle(t *testing.T) {
	svc, _ := newService()
	mustCreate(t, svc, "p1", 90)
	mustDo(t, svc.InitiatePlan("p1", svcBase.Add(-5*time.Minute)))
	mustDo(t, svc.FormStorage("p1"))
	mustDo(t, svc.FormIsland("p1"))
	mustDo(t, svc.RestoreLoad("p1", "feeder-1"))
	mustDo(t, svc.BeginReconnect("p1"))
	params := domain.SyncParams{FrequencyHz: 50, IslandFreqHz: 50, VoltageKV: 10, IslandVoltageKV: 10, PhaseDiffDeg: 0}
	mustDo(t, svc.CompleteReconnect("p1", params))
	p, _ := svc.GetPlan("p1")
	if p.State != domain.PlanCompleted || p.GridMode != domain.GridModeOnGrid {
		t.Fatalf("after lifecycle: state=%s grid=%s", p.State, p.GridMode)
	}
}

func TestServiceInitiateSLABreach(t *testing.T) {
	svc, _ := newService()
	mustCreate(t, svc, "p1", 90)
	if err := svc.InitiatePlan("p1", svcBase.Add(-11*time.Minute)); !errors.Is(err, domain.ErrSLABreach) {
		t.Fatalf("err = %v, want ErrSLABreach", err)
	}
}

func TestServiceTickSOCAutoShed(t *testing.T) {
	svc, _ := newService()
	mustCreate(t, svc, "p1", 31)
	mustDo(t, svc.InitiatePlan("p1", svcBase.Add(-5*time.Minute)))
	mustDo(t, svc.FormStorage("p1"))
	mustDo(t, svc.FormIsland("p1"))
	mustDo(t, svc.RestoreLoad("p1", "parks")) // SOC 31% > 30, tertiary restored
	for i := 0; i < 3; i++ {
		if _, err := svc.TickSOC("p1"); err != nil {
			t.Fatalf("tick %d: %v", i, err)
		}
	}
	p, _ := svc.GetPlan("p1")
	if p.Storage.SOC != 29.5 {
		t.Fatalf("soc = %v, want 29.5", p.Storage.SOC)
	}
	if p.Loads["parks"].Status != domain.LoadShed {
		t.Fatalf("parks should be auto-shed at critical SOC, got %s", p.Loads["parks"].Status)
	}
}

func TestServiceTickAlarmPauseAndResume(t *testing.T) {
	svc, _ := newService()
	mustCreate(t, svc, "p1", 90)
	mustDo(t, svc.InitiatePlan("p1", svcBase.Add(-5*time.Minute)))
	mustDo(t, svc.FormStorage("p1"))
	mustDo(t, svc.FormIsland("p1"))
	mustDo(t, svc.RestoreLoad("p1", "feeder-1"))
	alarmed, err := svc.TickAlarm("p1", 50) // above 45C limit
	mustDo(t, err)
	if !alarmed {
		t.Fatal("expected alarmed=true")
	}
	p, _ := svc.GetPlan("p1")
	if p.State != domain.PlanPaused {
		t.Fatalf("state = %s, want paused", p.State)
	}
	if _, err := svc.TickAlarm("p1", 30); err != nil { // clear temperature while paused
		t.Fatalf("tick alarm: %v", err)
	}
	mustDo(t, svc.Resume("p1"))
	p, _ = svc.GetPlan("p1")
	if p.State != domain.PlanRestoring || p.Alarmed {
		t.Fatalf("after resume: state=%s alarmed=%v", p.State, p.Alarmed)
	}
}

func TestServiceInspectAnomalyAndIdempotency(t *testing.T) {
	svc, _ := newService()
	mustCreate(t, svc, "p1", 90)
	req := InspectRequest{InfraredTempC: 60, CellVoltageV: 3.2, IdempotencyKey: "k1"}
	rec, err := svc.Inspect("p1", req)
	mustDo(t, err)
	if !rec.Anomaly || rec.WorkOrderID == "" {
		t.Fatalf("inspection should flag anomaly and open work order: %+v", rec)
	}
	rec2, err := svc.Inspect("p1", req)
	mustDo(t, err)
	if rec2.WorkOrderID != rec.WorkOrderID {
		t.Fatalf("dedup work order id mismatch: %s != %s", rec2.WorkOrderID, rec.WorkOrderID)
	}
	if len(svc.WorkOrdersForPlan("p1")) != 1 {
		t.Fatalf("work orders = %d, want 1", len(svc.WorkOrdersForPlan("p1")))
	}
}

func TestServiceReportWorkOrder(t *testing.T) {
	svc, _ := newService()
	mustCreate(t, svc, "p1", 90)
	rec, err := svc.Inspect("p1", InspectRequest{InfraredTempC: 60, CellVoltageV: 3.2})
	mustDo(t, err)
	mustDo(t, svc.ReportWorkOrder(rec.WorkOrderID))
	wo, _ := svc.GetWorkOrder(rec.WorkOrderID)
	if wo.State != domain.WOReported {
		t.Fatalf("work order state = %s, want reported", wo.State)
	}
}

func TestServiceCompleteReconnectBadSync(t *testing.T) {
	svc, _ := newService()
	mustCreate(t, svc, "p1", 90)
	mustDo(t, svc.InitiatePlan("p1", svcBase.Add(-5*time.Minute)))
	mustDo(t, svc.FormStorage("p1"))
	mustDo(t, svc.FormIsland("p1"))
	mustDo(t, svc.BeginReconnect("p1"))
	params := domain.SyncParams{FrequencyHz: 50, IslandFreqHz: 50, VoltageKV: 10, IslandVoltageKV: 10, PhaseDiffDeg: 30}
	if err := svc.CompleteReconnect("p1", params); !errors.Is(err, domain.ErrSyncOutOfRange) {
		t.Fatalf("err = %v, want ErrSyncOutOfRange", err)
	}
}
