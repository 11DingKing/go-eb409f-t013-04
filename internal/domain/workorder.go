package domain

import (
	"fmt"
	"time"
)

// WorkOrderState enumerates the maintenance work-order lifecycle.
type WorkOrderState string

const (
	WOOpen            WorkOrderState = "open"
	WOReported        WorkOrderState = "reported"         // reported to equipment vendor
	WORepairScheduled WorkOrderState = "repair_scheduled" // repair order generated
	WOResolved        WorkOrderState = "resolved"
	WOCancelled       WorkOrderState = "cancelled"
)

// WorkOrder tracks a battery-compartment anomaly from detection through vendor reporting and repair.
type WorkOrder struct {
	ID             string         `json:"id"`
	PlanID         string         `json:"plan_id"`
	Finding        string         `json:"finding"`
	DetectionAt    time.Time      `json:"detection_at"`
	ReportedAt     time.Time      `json:"reported_at"`
	State          WorkOrderState `json:"state"`
	ReportSLA      time.Duration  `json:"report_sla"`
	IdempotencyKey string         `json:"idempotency_key"`
}

// NewWorkOrder opens a work order for an inspection finding.
func NewWorkOrder(id, planID, finding string, detectionAt time.Time, reportSLA time.Duration, idemKey string) *WorkOrder {
	return &WorkOrder{
		ID:             id,
		PlanID:         planID,
		Finding:        finding,
		DetectionAt:    detectionAt,
		State:          WOOpen,
		ReportSLA:      reportSLA,
		IdempotencyKey: idemKey,
	}
}

// Report submits the anomaly to the equipment vendor and must occur within the report SLA
// counted from detection.
func (w *WorkOrder) Report(now time.Time) error {
	if w.State != WOOpen {
		return fmt.Errorf("%w: cannot report from %s", ErrInvalidTransition, w.State)
	}
	if elapsed := now.Sub(w.DetectionAt); elapsed > w.ReportSLA {
		return fmt.Errorf("%w: report %v after detection exceeds %v", ErrSLABreach, elapsed, w.ReportSLA)
	}
	w.State = WOReported
	w.ReportedAt = now
	return nil
}

// ScheduleRepair generates the repair order after the vendor has been notified.
func (w *WorkOrder) ScheduleRepair() error {
	if w.State != WOReported {
		return fmt.Errorf("%w: cannot schedule repair from %s", ErrInvalidTransition, w.State)
	}
	w.State = WORepairScheduled
	return nil
}

// Resolve closes the work order once the vendor has completed the repair.
func (w *WorkOrder) Resolve() error {
	if w.State != WORepairScheduled {
		return fmt.Errorf("%w: cannot resolve from %s", ErrInvalidTransition, w.State)
	}
	w.State = WOResolved
	return nil
}

// Cancel abandons an open or reported work order.
func (w *WorkOrder) Cancel() error {
	if w.State != WOOpen && w.State != WOReported {
		return fmt.Errorf("%w: cannot cancel from %s", ErrInvalidTransition, w.State)
	}
	w.State = WOCancelled
	return nil
}

// InspectionRecord captures a battery-compartment inspection.
type InspectionRecord struct {
	ID            string    `json:"id"`
	PlanID        string    `json:"plan_id"`
	At            time.Time `json:"at"`
	InfraredTempC float64   `json:"infrared_temp_c"`
	CellVoltageV  float64   `json:"cell_voltage_v"`
	Anomaly       bool      `json:"anomaly"`
	WorkOrderID   string    `json:"work_order_id"`
}
