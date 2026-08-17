package app

import (
	"testing"
	"time"

	"ejina-microgrid/internal/domain"
)

// TestCreatePlanWithoutReportedSOC covers plan creation when the caller does not
// report a state of charge. The plan has to start from a full battery so the SOC
// protection does not fire on a brand-new plan, and an explicitly reported SOC
// still has to be kept.
func TestCreatePlanWithoutReportedSOC(t *testing.T) {
	svc, _ := newService()

	p, err := svc.CreatePlan(CreatePlanRequest{ID: "p1", TempC: 25, Loads: svcLoads()})
	mustDo(t, err)
	if p.Storage.SOC != 100 {
		t.Errorf("storage SOC of a plan created without a reported SOC = %.1f, want 100", p.Storage.SOC)
	}
	if p.Storage.IsSOCCritical() {
		t.Errorf("a plan created without a reported SOC starts below the %.1f%% shed threshold (SOC %.1f%%)",
			p.Storage.SOCShedThreshold, p.Storage.SOC)
	}

	// Such a plan must be able to run the black start and take a tertiary load back.
	mustDo(t, svc.InitiatePlan("p1", svcBase.Add(-5*time.Minute)))
	mustDo(t, svc.FormStorage("p1"))
	mustDo(t, svc.FormIsland("p1"))
	if err := svc.RestoreLoad("p1", "parks"); err != nil {
		t.Errorf("restoring a tertiary load on a freshly created plan: %v", err)
	} else if got := p.Loads["parks"].Status; got != domain.LoadConnected {
		t.Errorf("parks status = %s, want %s", got, domain.LoadConnected)
	}

	// A reported SOC is still honoured verbatim.
	p2, err := svc.CreatePlan(CreatePlanRequest{ID: "p2", SOC: 42, TempC: 25, Loads: svcLoads()})
	mustDo(t, err)
	if p2.Storage.SOC != 42 {
		t.Errorf("storage SOC of a plan reporting 42%% = %.1f, want 42", p2.Storage.SOC)
	}
}
