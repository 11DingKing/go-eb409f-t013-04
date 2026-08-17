// Package app implements the application layer that orchestrates microgrid black-start
// plans, storage telemetry, inspections and maintenance work orders on top of the
// in-memory store and domain model.
package app

import (
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"time"

	"ejina-microgrid/internal/config"
	"ejina-microgrid/internal/domain"
	"ejina-microgrid/internal/store"
)

var (
	// ErrNotFound is returned when a requested plan or work order does not exist.
	ErrNotFound = errors.New("not found")
	// ErrConflict is returned for duplicate resources or conflicting state.
	ErrConflict = errors.New("conflict")
	// ErrBadRequest is returned for malformed or missing request fields.
	ErrBadRequest = errors.New("bad request")
)

// Service coordinates black-start operations. A single mutex serialises every mutating
// plan transition so that multi-step state-machine changes remain atomic against the
// in-memory store.
type Service struct {
	store *store.Store
	cfg   config.Config
	clock domain.Clock
	mu    sync.Mutex
}

// NewService constructs a service. A nil clock falls back to the system wall clock.
func NewService(s *store.Store, cfg config.Config, clock domain.Clock) *Service {
	if clock == nil {
		clock = domain.SystemClock{}
	}
	return &Service{store: s, cfg: cfg, clock: clock}
}

// Config returns the active configuration.
func (s *Service) Config() config.Config { return s.cfg }

// CreatePlanRequest is the payload for creating a black-start plan.
type CreatePlanRequest struct {
	ID    string        `json:"id"`
	SOC   float64       `json:"soc"`
	TempC float64       `json:"temp_c"`
	Loads []domain.Load `json:"loads"`
}

// CreatePlan builds and persists a new plan using the configured initiation SLA, storage
// rating and protection thresholds.
func (s *Service) CreatePlan(req CreatePlanRequest) (*domain.BlackStartPlan, error) {
	if req.ID == "" {
		return nil, fmt.Errorf("%w: plan id is required", ErrBadRequest)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.store.GetPlan(req.ID); ok {
		return nil, fmt.Errorf("%w: plan %s already exists", ErrConflict, req.ID)
	}
	// A caller that does not report a state of charge gets a full battery; a
	// zero SOC would put a brand-new plan straight into SOC protection.
	if req.SOC <= 0 {
		req.SOC = 100.0
	}
	storage := domain.NewStorageUnit(req.SOC, req.TempC, s.cfg.StorageRatedKW, s.cfg.TempLimitC, s.cfg.SOCShedThreshold)
	plan := domain.NewBlackStartPlan(req.ID, s.cfg.InitiateSLA.Std(), storage, req.Loads)
	s.store.PutPlan(plan)
	return plan, nil
}

func (s *Service) plan(id string) (*domain.BlackStartPlan, error) {
	p, ok := s.store.GetPlan(id)
	if !ok {
		return nil, fmt.Errorf("%w: plan %s", ErrNotFound, id)
	}
	return p, nil
}

func (s *Service) workOrder(id string) (*domain.WorkOrder, error) {
	w, ok := s.store.GetWorkOrder(id)
	if !ok {
		return nil, fmt.Errorf("%w: work order %s", ErrNotFound, id)
	}
	return w, nil
}

// InitiatePlan starts a plan after a main-grid fault. A zero faultAt defaults to now.
func (s *Service) InitiatePlan(planID string, faultAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.plan(planID)
	if err != nil {
		return err
	}
	if faultAt.IsZero() {
		faultAt = s.clock.Now()
	}
	return p.Initiate(faultAt, s.clock.Now())
}

// FormStorage drives the storage station into grid-forming voltage-source mode.
func (s *Service) FormStorage(planID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.plan(planID)
	if err != nil {
		return err
	}
	return p.FormStorage()
}

// FormIsland establishes the off-grid island, shedding non-critical loads.
func (s *Service) FormIsland(planID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.plan(planID)
	if err != nil {
		return err
	}
	return p.FormIsland()
}

// RestoreLoad reconnects a previously shed load.
func (s *Service) RestoreLoad(planID, loadID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.plan(planID)
	if err != nil {
		return err
	}
	return p.RestoreLoad(loadID)
}

// ShedLoad disconnects a non-critical load.
func (s *Service) ShedLoad(planID, loadID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.plan(planID)
	if err != nil {
		return err
	}
	return p.ShedLoad(loadID)
}

// PauseAlarm suspends restoration because of a battery temperature alarm.
func (s *Service) PauseAlarm(planID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.plan(planID)
	if err != nil {
		return err
	}
	return p.PauseAlarm()
}

// Resume continues restoration after the alarm clears.
func (s *Service) Resume(planID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.plan(planID)
	if err != nil {
		return err
	}
	return p.Resume()
}

// BeginReconnect starts automatic synchronisation.
func (s *Service) BeginReconnect(planID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.plan(planID)
	if err != nil {
		return err
	}
	return p.BeginReconnect()
}

// CompleteReconnect verifies the PCC synchronisation parameters against the configured
// tolerances and, when they check out, closes the synchronising switch.
func (s *Service) CompleteReconnect(planID string, params domain.SyncParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.plan(planID)
	if err != nil {
		return err
	}
	if err := domain.SyncAllowed(params, s.cfg.Sync); err != nil {
		return err
	}
	return p.CompleteReconnect(s.clock.Now())
}

// FailReconnect returns the plan to islanded operation after a failed synchronisation.
func (s *Service) FailReconnect(planID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.plan(planID)
	if err != nil {
		return err
	}
	return p.FailReconnect()
}

// Fail aborts the plan from any state.
func (s *Service) Fail(planID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.plan(planID)
	if err != nil {
		return err
	}
	p.Fail()
	return nil
}

// TickSOC drains the storage state of charge by the configured per-tick amount and, when SOC
// falls below the protection threshold, automatically sheds tertiary loads. It returns the
// resulting storage telemetry.
func (s *Service) TickSOC(planID string) (domain.StorageUnit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.plan(planID)
	if err != nil {
		return domain.StorageUnit{}, err
	}
	p.Storage.SOC -= s.cfg.SOCDrainPerTick
	if p.Storage.SOC < 0 {
		p.Storage.SOC = 0
	}
	if p.Storage.IsSOCCritical() {
		for id, l := range p.Loads {
			if l.Level == domain.LoadLevelTertiary && l.Status == domain.LoadConnected {
				_ = p.ShedLoad(id)
			}
		}
	}
	return *p.Storage, nil
}

// TickAlarm records a battery temperature reading and, when the alarm threshold is exceeded
// during restoration or islanding, pauses load restoration.
func (s *Service) TickAlarm(planID string, tempC float64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.plan(planID)
	if err != nil {
		return false, err
	}
	p.Storage.TempC = tempC
	alarmed := p.Storage.IsTempAlarm()
	if alarmed && (p.State == domain.PlanRestoring || p.State == domain.PlanIslanded) {
		_ = p.PauseAlarm()
	}
	return alarmed, nil
}

// InspectRequest is the payload for a battery-compartment inspection.
type InspectRequest struct {
	InfraredTempC  float64 `json:"infrared_temp_c"`
	CellVoltageV   float64 `json:"cell_voltage_v"`
	IdempotencyKey string  `json:"idempotency_key"`
}

// Inspect records a battery-compartment inspection and, on anomaly, opens a maintenance work
// order. An idempotency key deduplicates work-order creation across retried inspections.
func (s *Service) Inspect(planID string, req InspectRequest) (*domain.InspectionRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.plan(planID); err != nil {
		return nil, err
	}
	now := s.clock.Now()
	anomaly := req.InfraredTempC > s.cfg.TempLimitC || req.CellVoltageV <= 0
	rec := &domain.InspectionRecord{
		ID:            newID(planID + "-insp"),
		PlanID:        planID,
		At:            now,
		InfraredTempC: req.InfraredTempC,
		CellVoltageV:  req.CellVoltageV,
		Anomaly:       anomaly,
	}
	if anomaly {
		woID := newID(planID + "-wo")
		if req.IdempotencyKey != "" {
			if existing, claimed := s.store.ClaimIdempotencyKey(req.IdempotencyKey, woID); !claimed {
				rec.WorkOrderID = existing.ID
				s.store.PutInspection(rec)
				return rec, nil
			}
		}
		wo := domain.NewWorkOrder(woID, planID,
			fmt.Sprintf("infrared %.1fc cell %.2fv", req.InfraredTempC, req.CellVoltageV),
			now, s.cfg.ReportSLA.Std(), req.IdempotencyKey)
		s.store.PutWorkOrder(wo)
		rec.WorkOrderID = wo.ID
	}
	s.store.PutInspection(rec)
	return rec, nil
}

// ReportWorkOrder submits an anomaly to the equipment vendor within the report SLA.
func (s *Service) ReportWorkOrder(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.workOrder(id)
	if err != nil {
		return err
	}
	return w.Report(s.clock.Now())
}

// ScheduleRepair generates a repair order after the vendor has been notified.
func (s *Service) ScheduleRepair(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.workOrder(id)
	if err != nil {
		return err
	}
	return w.ScheduleRepair()
}

// ResolveWorkOrder closes a work order once the repair is complete.
func (s *Service) ResolveWorkOrder(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.workOrder(id)
	if err != nil {
		return err
	}
	return w.Resolve()
}

// CancelWorkOrder abandons an open or reported work order.
func (s *Service) CancelWorkOrder(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.workOrder(id)
	if err != nil {
		return err
	}
	return w.Cancel()
}

// ListPlans returns all plans.
func (s *Service) ListPlans() []*domain.BlackStartPlan { return s.store.ListPlans() }

// GetPlan returns a plan by id.
func (s *Service) GetPlan(id string) (*domain.BlackStartPlan, error) { return s.plan(id) }

// WorkOrdersForPlan returns work orders associated with a plan.
func (s *Service) WorkOrdersForPlan(planID string) []*domain.WorkOrder {
	return s.store.WorkOrdersForPlan(planID)
}

// InspectionsForPlan returns inspection records for a plan.
func (s *Service) InspectionsForPlan(planID string) []*domain.InspectionRecord {
	return s.store.InspectionsForPlan(planID)
}

// GetWorkOrder returns a work order by id.
func (s *Service) GetWorkOrder(id string) (*domain.WorkOrder, error) { return s.workOrder(id) }

// newID returns a collision-resistant identifier with the given prefix.
func newID(prefix string) string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s-%x", prefix, b[:])
}
