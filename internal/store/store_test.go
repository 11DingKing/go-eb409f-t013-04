package store

import (
	"testing"
	"time"

	"ejina-microgrid/internal/domain"
)

func TestPlanRoundTrip(t *testing.T) {
	s := New()
	p := domain.NewBlackStartPlan("p1", 10*time.Minute, domain.NewStorageUnit(90, 25, 5000, 45, 30), nil)
	s.PutPlan(p)
	got, ok := s.GetPlan("p1")
	if !ok {
		t.Fatal("plan not found after put")
	}
	if got != p {
		t.Fatal("returned plan is not the stored plan")
	}
	if _, ok := s.GetPlan("missing"); ok {
		t.Fatal("missing plan should not be found")
	}
	if len(s.ListPlans()) != 1 {
		t.Fatalf("list plans = %d, want 1", len(s.ListPlans()))
	}
}

func TestWorkOrderRoundTrip(t *testing.T) {
	s := New()
	w := domain.NewWorkOrder("wo-1", "p1", "finding", time.Now(), 30*time.Minute, "")
	s.PutWorkOrder(w)
	got, ok := s.GetWorkOrder("wo-1")
	if !ok || got != w {
		t.Fatal("work order round trip failed")
	}
	// associate a second work order with the same plan
	w2 := domain.NewWorkOrder("wo-2", "p1", "other", time.Now(), 30*time.Minute, "")
	s.PutWorkOrder(w2)
	if len(s.WorkOrdersForPlan("p1")) != 2 {
		t.Fatalf("work orders for plan = %d, want 2", len(s.WorkOrdersForPlan("p1")))
	}
	if len(s.WorkOrdersForPlan("other")) != 0 {
		t.Fatalf("work orders for unknown plan = %d, want 0", len(s.WorkOrdersForPlan("other")))
	}
}

func TestInspectionRoundTrip(t *testing.T) {
	s := New()
	r := &domain.InspectionRecord{ID: "insp-1", PlanID: "p1", At: time.Now()}
	s.PutInspection(r)
	got := s.InspectionsForPlan("p1")
	if len(got) != 1 || got[0].ID != "insp-1" {
		t.Fatalf("inspections = %v, want insp-1", got)
	}
}

func TestClaimIdempotencyKey(t *testing.T) {
	s := New()
	w := domain.NewWorkOrder("wo-1", "p1", "finding", time.Now(), 30*time.Minute, "")
	s.PutWorkOrder(w)

	// an empty key is never reserved and reports claimed=true
	if existing, claimed := s.ClaimIdempotencyKey("", "wo-x"); existing != nil || !claimed {
		t.Fatal("empty key should not reserve and should return claimed=true")
	}

	// first claim of a real key succeeds
	if existing, claimed := s.ClaimIdempotencyKey("key-1", "wo-1"); existing != nil || !claimed {
		t.Fatalf("first claim: existing=%v claimed=%v", existing, claimed)
	}

	// second claim of the same key returns the existing work order and claimed=false
	existing, claimed := s.ClaimIdempotencyKey("key-1", "wo-2")
	if claimed || existing == nil || existing.ID != "wo-1" {
		t.Fatalf("duplicate claim: existing=%v claimed=%v", existing, claimed)
	}

	// a different key is independent
	if existing, claimed := s.ClaimIdempotencyKey("key-2", "wo-2"); existing != nil || !claimed {
		t.Fatalf("second key claim: existing=%v claimed=%v", existing, claimed)
	}
}
