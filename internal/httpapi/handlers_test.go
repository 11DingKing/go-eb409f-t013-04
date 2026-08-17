package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ejina-microgrid/internal/app"
	"ejina-microgrid/internal/config"
	"ejina-microgrid/internal/domain"
	"ejina-microgrid/internal/store"
)

var apiBase = time.Date(2026, 8, 17, 12, 0, 0, 0, time.UTC)

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time { return c.t }

func newServer() (*Server, *fakeClock) {
	clk := &fakeClock{t: apiBase}
	return NewServer(app.NewService(store.New(), config.Default(), clk)), clk
}

func apiLoads() []domain.Load {
	return []domain.Load{
		{ID: "hospital", Name: "Hospital", Level: domain.LoadLevelCritical},
		{ID: "feeder-1", Name: "Feeder 1", Level: domain.LoadLevelPrimary},
		{ID: "feeder-2", Name: "Feeder 2", Level: domain.LoadLevelSecondary},
		{ID: "parks", Name: "Parks", Level: domain.LoadLevelTertiary},
	}
}

func do(t *testing.T, srv *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	return rr
}

func decode(t *testing.T, rr *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rr.Body.Bytes(), v); err != nil {
		t.Fatalf("decode body %q: %v", rr.Body.String(), err)
	}
}

func assertOK(t *testing.T, rr *httptest.ResponseRecorder) {
	t.Helper()
	if rr.Code < 200 || rr.Code >= 300 {
		t.Fatalf("status %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHealthz(t *testing.T) {
	srv, _ := newServer()
	rr := do(t, srv, http.MethodGet, "/healthz", nil)
	assertOK(t, rr)
}

func TestHTTPCreateAndGetPlan(t *testing.T) {
	srv, _ := newServer()
	rr := do(t, srv, http.MethodPost, "/plans", app.CreatePlanRequest{ID: "p1", SOC: 90, TempC: 25, Loads: apiLoads()})
	if rr.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", rr.Code)
	}
	var plan domain.BlackStartPlan
	decode(t, rr, &plan)
	if plan.ID != "p1" || plan.State != domain.PlanIdle {
		t.Fatalf("plan = %+v", plan)
	}
	if rr := do(t, srv, http.MethodGet, "/plans/p1", nil); rr.Code != http.StatusOK {
		t.Fatalf("get plan status = %d", rr.Code)
	}
	if rr := do(t, srv, http.MethodGet, "/plans/missing", nil); rr.Code != http.StatusNotFound {
		t.Fatalf("get missing status = %d, want 404", rr.Code)
	}
}

func TestHTTPDuplicatePlan(t *testing.T) {
	srv, _ := newServer()
	assertOK(t, do(t, srv, http.MethodPost, "/plans", app.CreatePlanRequest{ID: "p1", SOC: 90, Loads: apiLoads()}))
	if rr := do(t, srv, http.MethodPost, "/plans", app.CreatePlanRequest{ID: "p1", SOC: 90, Loads: apiLoads()}); rr.Code != http.StatusConflict {
		t.Fatalf("duplicate status = %d, want 409", rr.Code)
	}
}

func TestHTTPFullLifecycle(t *testing.T) {
	srv, _ := newServer()
	assertOK(t, do(t, srv, http.MethodPost, "/plans", app.CreatePlanRequest{ID: "p1", SOC: 90, TempC: 25, Loads: apiLoads()}))
	assertOK(t, do(t, srv, http.MethodPost, "/plans/p1/initiate", map[string]any{
		"fault_at": apiBase.Add(-5 * time.Minute).Format(time.RFC3339Nano),
	}))
	assertOK(t, do(t, srv, http.MethodPost, "/plans/p1/form-storage", nil))
	assertOK(t, do(t, srv, http.MethodPost, "/plans/p1/form-island", nil))
	assertOK(t, do(t, srv, http.MethodPost, "/plans/p1/loads/feeder-1/restore", nil))
	assertOK(t, do(t, srv, http.MethodPost, "/plans/p1/begin-reconnect", nil))
	assertOK(t, do(t, srv, http.MethodPost, "/plans/p1/complete-reconnect", map[string]any{
		"sync_params": map[string]any{
			"frequency_hz": 50, "island_freq_hz": 50,
			"voltage_kv": 10, "island_voltage_kv": 10, "phase_diff_deg": 0,
		},
	}))
	rr := do(t, srv, http.MethodGet, "/plans/p1", nil)
	var plan domain.BlackStartPlan
	decode(t, rr, &plan)
	if plan.State != domain.PlanCompleted {
		t.Fatalf("state = %s, want completed", plan.State)
	}
}

func TestHTTPCompleteReconnectBadSync(t *testing.T) {
	srv, _ := newServer()
	assertOK(t, do(t, srv, http.MethodPost, "/plans", app.CreatePlanRequest{ID: "p1", SOC: 90, TempC: 25, Loads: apiLoads()}))
	assertOK(t, do(t, srv, http.MethodPost, "/plans/p1/initiate", map[string]any{
		"fault_at": apiBase.Add(-5 * time.Minute).Format(time.RFC3339Nano),
	}))
	assertOK(t, do(t, srv, http.MethodPost, "/plans/p1/form-storage", nil))
	assertOK(t, do(t, srv, http.MethodPost, "/plans/p1/form-island", nil))
	assertOK(t, do(t, srv, http.MethodPost, "/plans/p1/begin-reconnect", nil))
	rr := do(t, srv, http.MethodPost, "/plans/p1/complete-reconnect", map[string]any{
		"sync_params": map[string]any{"phase_diff_deg": 30},
	})
	if rr.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", rr.Code)
	}
}

func TestHTTPInspectAnomalyAndReport(t *testing.T) {
	srv, _ := newServer()
	assertOK(t, do(t, srv, http.MethodPost, "/plans", app.CreatePlanRequest{ID: "p1", SOC: 90, TempC: 25, Loads: apiLoads()}))
	rr := do(t, srv, http.MethodPost, "/plans/p1/inspect", app.InspectRequest{InfraredTempC: 60, CellVoltageV: 3.2})
	if rr.Code != http.StatusCreated {
		t.Fatalf("inspect status = %d, want 201", rr.Code)
	}
	var rec domain.InspectionRecord
	decode(t, rr, &rec)
	if !rec.Anomaly || rec.WorkOrderID == "" {
		t.Fatalf("expected anomaly with work order: %+v", rec)
	}
	if rr := do(t, srv, http.MethodPost, "/work-orders/"+rec.WorkOrderID+"/report", nil); rr.Code != http.StatusOK {
		t.Fatalf("report status = %d, want 200", rr.Code)
	}
}

func TestHTTPIdempotentInspect(t *testing.T) {
	srv, _ := newServer()
	assertOK(t, do(t, srv, http.MethodPost, "/plans", app.CreatePlanRequest{ID: "p1", SOC: 90, TempC: 25, Loads: apiLoads()}))
	req := app.InspectRequest{InfraredTempC: 60, CellVoltageV: 3.2, IdempotencyKey: "k1"}
	var rec1 domain.InspectionRecord
	decode(t, do(t, srv, http.MethodPost, "/plans/p1/inspect", req), &rec1)
	var rec2 domain.InspectionRecord
	decode(t, do(t, srv, http.MethodPost, "/plans/p1/inspect", req), &rec2)
	if rec1.WorkOrderID != rec2.WorkOrderID {
		t.Fatalf("idempotent work order id mismatch: %s != %s", rec1.WorkOrderID, rec2.WorkOrderID)
	}
	rr := do(t, srv, http.MethodGet, "/plans/p1/work-orders", nil)
	var wos []*domain.WorkOrder
	decode(t, rr, &wos)
	if len(wos) != 1 {
		t.Fatalf("work orders = %d, want 1", len(wos))
	}
}

func TestHTTPTickAlarm(t *testing.T) {
	srv, _ := newServer()
	assertOK(t, do(t, srv, http.MethodPost, "/plans", app.CreatePlanRequest{ID: "p1", SOC: 90, TempC: 25, Loads: apiLoads()}))
	assertOK(t, do(t, srv, http.MethodPost, "/plans/p1/initiate", map[string]any{
		"fault_at": apiBase.Add(-5 * time.Minute).Format(time.RFC3339Nano),
	}))
	assertOK(t, do(t, srv, http.MethodPost, "/plans/p1/form-storage", nil))
	assertOK(t, do(t, srv, http.MethodPost, "/plans/p1/form-island", nil))
	assertOK(t, do(t, srv, http.MethodPost, "/plans/p1/loads/feeder-1/restore", nil))
	rr := do(t, srv, http.MethodPost, "/plans/p1/tick-alarm", map[string]any{"temp_c": 50})
	var resp tickAlarmResponse
	decode(t, rr, &resp)
	if !resp.Alarmed {
		t.Fatal("expected alarmed=true")
	}
	// restoration should now be paused
	if got := do(t, srv, http.MethodPost, "/plans/p1/loads/feeder-2/restore", nil); got.Code != http.StatusConflict {
		t.Fatalf("restore while paused status = %d, want 409", got.Code)
	}
}
