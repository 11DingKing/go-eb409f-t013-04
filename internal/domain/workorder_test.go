package domain

import (
	"errors"
	"testing"
	"time"
)

func newTestWorkOrder() *WorkOrder {
	return NewWorkOrder("wo-1", "plan-1", "cell overheating", baseTime, 30*time.Minute, "")
}

func TestWorkOrderReport(t *testing.T) {
	w := newTestWorkOrder()
	if err := w.Report(baseTime.Add(5 * time.Minute)); err != nil {
		t.Fatalf("report: %v", err)
	}
	if w.State != WOReported || !w.ReportedAt.Equal(baseTime.Add(5*time.Minute)) {
		t.Fatalf("after report: state=%s reported_at=%v", w.State, w.ReportedAt)
	}
	// reporting twice is an invalid transition
	if err := w.Report(baseTime.Add(6 * time.Minute)); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v, want ErrInvalidTransition", err)
	}
}

func TestWorkOrderReportSLABreach(t *testing.T) {
	w := newTestWorkOrder()
	if err := w.Report(baseTime.Add(31 * time.Minute)); !errors.Is(err, ErrSLABreach) {
		t.Fatalf("err = %v, want ErrSLABreach", err)
	}
	if w.State != WOOpen {
		t.Fatalf("state should remain open on SLA breach, got %s", w.State)
	}
}

func TestWorkOrderScheduleRepair(t *testing.T) {
	w := newTestWorkOrder()
	if err := w.ScheduleRepair(); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v, want ErrInvalidTransition before reporting", err)
	}
	if err := w.Report(baseTime.Add(1 * time.Minute)); err != nil {
		t.Fatalf("report: %v", err)
	}
	if err := w.ScheduleRepair(); err != nil {
		t.Fatalf("schedule repair: %v", err)
	}
	if w.State != WORepairScheduled {
		t.Fatalf("state = %s, want repair_scheduled", w.State)
	}
}

func TestWorkOrderResolve(t *testing.T) {
	w := newTestWorkOrder()
	_ = w.Report(baseTime.Add(1 * time.Minute))
	if err := w.Resolve(); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v, want ErrInvalidTransition before scheduling", err)
	}
	_ = w.ScheduleRepair()
	if err := w.Resolve(); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if w.State != WOResolved {
		t.Fatalf("state = %s, want resolved", w.State)
	}
}

func TestWorkOrderCancel(t *testing.T) {
	// cancel from open
	w := newTestWorkOrder()
	if err := w.Cancel(); err != nil {
		t.Fatalf("cancel open: %v", err)
	}
	if w.State != WOCancelled {
		t.Fatalf("state = %s, want cancelled", w.State)
	}
	// cancel from reported
	w2 := newTestWorkOrder()
	_ = w2.Report(baseTime.Add(1 * time.Minute))
	if err := w2.Cancel(); err != nil {
		t.Fatalf("cancel reported: %v", err)
	}
	// cancel from resolved is refused
	w3 := newTestWorkOrder()
	_ = w3.Report(baseTime.Add(1 * time.Minute))
	_ = w3.ScheduleRepair()
	_ = w3.Resolve()
	if err := w3.Cancel(); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v, want ErrInvalidTransition", err)
	}
}
