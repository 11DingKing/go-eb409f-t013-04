package store

import (
	"sync"

	"ejina-microgrid/internal/domain"
)

// Store is the in-memory, concurrency-safe persistence layer. It holds pointers to domain
// aggregates; the map itself is guarded by a read/write mutex, while each aggregate's own
// state is guarded by the application service's per-plan lock.
type Store struct {
	mu          sync.RWMutex
	plans       map[string]*domain.BlackStartPlan
	workOrders  map[string]*domain.WorkOrder
	idem        map[string]string // idempotency key -> work order id
	inspections map[string]*domain.InspectionRecord
}

// New constructs an empty store.
func New() *Store {
	return &Store{
		plans:       make(map[string]*domain.BlackStartPlan),
		workOrders:  make(map[string]*domain.WorkOrder),
		idem:        make(map[string]string),
		inspections: make(map[string]*domain.InspectionRecord),
	}
}

// PutPlan inserts or replaces a plan.
func (s *Store) PutPlan(p *domain.BlackStartPlan) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.plans[p.ID] = p
}

// GetPlan returns the plan with the given id.
func (s *Store) GetPlan(id string) (*domain.BlackStartPlan, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.plans[id]
	return p, ok
}

// ListPlans returns all plans.
func (s *Store) ListPlans() []*domain.BlackStartPlan {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*domain.BlackStartPlan, 0, len(s.plans))
	for _, p := range s.plans {
		out = append(out, p)
	}
	return out
}

// PutWorkOrder inserts or replaces a work order.
func (s *Store) PutWorkOrder(w *domain.WorkOrder) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.workOrders[w.ID] = w
}

// GetWorkOrder returns the work order with the given id.
func (s *Store) GetWorkOrder(id string) (*domain.WorkOrder, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	w, ok := s.workOrders[id]
	return w, ok
}

// ClaimIdempotencyKey atomically reserves an idempotency key for a new work order. If the key
// is already claimed it returns the existing work order and claimed=false; otherwise it records
// the reservation for woID and returns claimed=true. An empty key is never reserved.
func (s *Store) ClaimIdempotencyKey(key, woID string) (existing *domain.WorkOrder, claimed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if key == "" {
		return nil, true
	}
	if id, ok := s.idem[key]; ok {
		return s.workOrders[id], false
	}
	s.idem[key] = woID
	return nil, true
}

// WorkOrdersForPlan returns all work orders associated with a plan.
func (s *Store) WorkOrdersForPlan(planID string) []*domain.WorkOrder {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []*domain.WorkOrder
	for _, w := range s.workOrders {
		if w.PlanID == planID {
			out = append(out, w)
		}
	}
	return out
}

// PutInspection inserts or replaces an inspection record.
func (s *Store) PutInspection(r *domain.InspectionRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inspections[r.ID] = r
}

// InspectionsForPlan returns inspection records for a plan.
func (s *Store) InspectionsForPlan(planID string) []*domain.InspectionRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []*domain.InspectionRecord
	for _, r := range s.inspections {
		if r.PlanID == planID {
			out = append(out, r)
		}
	}
	return out
}
