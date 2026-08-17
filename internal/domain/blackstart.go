package domain

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

// PlanState enumerates the lifecycle of a black-start plan.
type PlanState string

const (
	PlanIdle         PlanState = "idle"
	PlanInitiated    PlanState = "initiated"    // fault detected, plan started within SLA
	PlanForming      PlanState = "forming"      // storage forming voltage source; wind/PV exit MPPT
	PlanIslanded     PlanState = "islanded"     // microgrid running off-grid
	PlanRestoring    PlanState = "restoring"    // restoring non-critical loads
	PlanPaused       PlanState = "paused"       // temperature alarm; load restoration paused
	PlanReconnecting PlanState = "reconnecting" // synchroniser verifying PCC parameters
	PlanCompleted    PlanState = "completed"    // reconnected to main grid
	PlanFailed       PlanState = "failed"
)

// Errors returned by plan transitions.
var (
	ErrInvalidTransition = errors.New("invalid state transition")
	ErrSLABreach         = errors.New("SLA breach")
	ErrActiveAlarm       = errors.New("active alarm prevents operation")
	ErrSOCInsufficient   = errors.New("storage SOC below shed threshold")
	ErrNotConnected      = errors.New("load is not connected")
	ErrAlreadyConnected  = errors.New("load already connected")
	ErrCriticalLoad      = errors.New("cannot shed critical load")
	ErrUnknownLoad       = errors.New("unknown load")
)

// BlackStartPlan is the aggregate root coordinating a black-start operation across storage,
// distributed sources and served loads.
type BlackStartPlan struct {
	ID          string              `json:"id"`
	State       PlanState           `json:"state"`
	GridMode    GridMode            `json:"grid_mode"`
	FaultAt     time.Time           `json:"fault_at"`
	InitiatedAt time.Time           `json:"initiated_at"`
	CompletedAt time.Time           `json:"completed_at"`
	InitiateSLA time.Duration       `json:"initiate_sla"`
	Sources     map[SourceKind]bool `json:"sources"` // true while wind/PV run MPPT; false after exiting MPPT
	Storage     *StorageUnit        `json:"storage"`
	Loads       map[string]Load     `json:"loads"`
	loadOrder   []string            `json:"-"`
	Alarmed     bool                `json:"alarmed"`
}

// NewBlackStartPlan builds a plan in the idle, on-grid state with all loads connected.
func NewBlackStartPlan(id string, initiateSLA time.Duration, storage *StorageUnit, loads []Load) *BlackStartPlan {
	p := &BlackStartPlan{
		ID:          id,
		State:       PlanIdle,
		GridMode:    GridModeOnGrid,
		InitiateSLA: initiateSLA,
		Sources: map[SourceKind]bool{
			SourceWind: true,
			SourcePV:   true,
		},
		Storage: storage,
		Loads:   make(map[string]Load),
	}
	for _, l := range loads {
		l.Status = LoadConnected
		p.Loads[l.ID] = l
		p.loadOrder = append(p.loadOrder, l.ID)
	}
	sort.SliceStable(p.loadOrder, func(i, j int) bool {
		return loadPriority(p.Loads[p.loadOrder[i]].Level) < loadPriority(p.Loads[p.loadOrder[j]].Level)
	})
	return p
}

// loadPriority ranks loads so critical loads restore first and tertiary loads last.
func loadPriority(l LoadLevel) int {
	switch l {
	case LoadLevelCritical:
		return 0
	case LoadLevelPrimary:
		return 1
	case LoadLevelSecondary:
		return 2
	case LoadLevelTertiary:
		return 3
	}
	return 4
}

// Initiate starts the black-start plan after a main-grid single-circuit fault. It must be
// invoked within the configured initiation SLA counted from the fault time.
func (p *BlackStartPlan) Initiate(faultAt, now time.Time) error {
	if p.State != PlanIdle {
		return fmt.Errorf("%w: cannot initiate from %s", ErrInvalidTransition, p.State)
	}
	if elapsed := now.Sub(faultAt); elapsed > p.InitiateSLA {
		return fmt.Errorf("%w: black start initiated %v after fault, exceeding %v", ErrSLABreach, elapsed, p.InitiateSLA)
	}
	p.State = PlanInitiated
	p.GridMode = GridModeOffGrid
	p.FaultAt = faultAt
	p.InitiatedAt = now
	return nil
}

// FormStorage drives the grid-forming storage station into voltage-source mode and exits
// maximum-power-point tracking on the wind farm and PV station.
func (p *BlackStartPlan) FormStorage() error {
	if p.State != PlanInitiated {
		return fmt.Errorf("%w: cannot form storage from %s", ErrInvalidTransition, p.State)
	}
	if err := p.Storage.FormVoltageSource(); err != nil {
		return err
	}
	p.Sources[SourceWind] = false
	p.Sources[SourcePV] = false
	p.State = PlanForming
	return nil
}

// FormIsland establishes the off-grid island, shedding all non-critical loads so that only
// protected (hospital, water) loads remain energised.
func (p *BlackStartPlan) FormIsland() error {
	if p.State != PlanForming {
		return fmt.Errorf("%w: cannot form island from %s", ErrInvalidTransition, p.State)
	}
	p.GridMode = GridModeOffGrid
	for id, l := range p.Loads {
		if l.Level != LoadLevelCritical {
			l.Status = LoadShed
			p.Loads[id] = l
		}
	}
	p.State = PlanIslanded
	return nil
}

// RestoreLoad reconnects a previously shed load. Tertiary loads are refused while SOC is
// below the shed threshold, and all restoration is refused while a temperature alarm is active.
func (p *BlackStartPlan) RestoreLoad(loadID string) error {
	if p.State != PlanIslanded && p.State != PlanRestoring {
		return fmt.Errorf("%w: cannot restore load from %s", ErrInvalidTransition, p.State)
	}
	l, ok := p.Loads[loadID]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownLoad, loadID)
	}
	if l.Status == LoadConnected {
		return ErrAlreadyConnected
	}
	if p.Alarmed {
		return fmt.Errorf("%w: temperature alarm active, load restoration paused", ErrActiveAlarm)
	}
	if l.Level == LoadLevelTertiary && p.Storage.IsSOCCritical() {
		return fmt.Errorf("%w: SOC %.1f%% below %.1f%%, refusing tertiary load", ErrSOCInsufficient, p.Storage.SOC, p.Storage.SOCShedThreshold)
	}
	l.Status = LoadConnected
	p.Loads[loadID] = l
	p.State = PlanRestoring
	return nil
}

// ShedLoad disconnects a load. Critical loads are never shed.
func (p *BlackStartPlan) ShedLoad(loadID string) error {
	if p.State != PlanIslanded && p.State != PlanRestoring && p.State != PlanReconnecting {
		return fmt.Errorf("%w: cannot shed load from %s", ErrInvalidTransition, p.State)
	}
	l, ok := p.Loads[loadID]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownLoad, loadID)
	}
	if l.Status == LoadShed {
		return ErrNotConnected
	}
	if l.Level == LoadLevelCritical {
		return fmt.Errorf("%w: %s", ErrCriticalLoad, loadID)
	}
	l.Status = LoadShed
	p.Loads[loadID] = l
	return nil
}

// PauseAlarm suspends load restoration because a battery-compartment temperature alarm has
// been raised; non-critical load access is paused pending maintenance.
func (p *BlackStartPlan) PauseAlarm() error {
	if p.State != PlanRestoring && p.State != PlanIslanded {
		return fmt.Errorf("%w: cannot pause from %s", ErrInvalidTransition, p.State)
	}
	p.Alarmed = true
	p.State = PlanPaused
	return nil
}

// Resume continues load restoration after maintenance has restored the storage unit to rated power.
func (p *BlackStartPlan) Resume() error {
	if p.State != PlanPaused {
		return fmt.Errorf("%w: cannot resume from %s", ErrInvalidTransition, p.State)
	}
	if p.Storage.IsTempAlarm() {
		return fmt.Errorf("%w: storage temperature still above limit", ErrActiveAlarm)
	}
	p.Alarmed = false
	p.State = PlanRestoring
	return nil
}

// BeginReconnect starts automatic synchronisation. It refuses to proceed with an active
// temperature alarm or a faulted storage unit so that the grid is never reconnected under fault.
func (p *BlackStartPlan) BeginReconnect() error {
	if p.State != PlanIslanded && p.State != PlanRestoring {
		return fmt.Errorf("%w: cannot begin reconnect from %s", ErrInvalidTransition, p.State)
	}
	if p.Alarmed || p.Storage.IsTempAlarm() {
		return fmt.Errorf("%w: cannot reconnect with active temperature alarm", ErrActiveAlarm)
	}
	if p.Storage.State == StorageFaulted {
		return fmt.Errorf("%w: storage faulted, refuse forced reconnection", ErrActiveAlarm)
	}
	p.State = PlanReconnecting
	return nil
}

// CompleteReconnect closes the synchronising switch after all PCC parameters check out,
// returning the microgrid to the main grid and energising all loads.
func (p *BlackStartPlan) CompleteReconnect(now time.Time) error {
	if p.State != PlanReconnecting {
		return fmt.Errorf("%w: cannot complete reconnect from %s", ErrInvalidTransition, p.State)
	}
	p.GridMode = GridModeOnGrid
	for id, l := range p.Loads {
		l.Status = LoadConnected
		p.Loads[id] = l
	}
	p.State = PlanCompleted
	p.CompletedAt = now
	return nil
}

// FailReconnect falls back to off-grid islanded operation after a failed synchronisation,
// retaining all currently served loads; forced reconnection under fault is never attempted.
func (p *BlackStartPlan) FailReconnect() error {
	if p.State != PlanReconnecting {
		return fmt.Errorf("%w: cannot fail reconnect from %s", ErrInvalidTransition, p.State)
	}
	p.State = PlanIslanded
	p.GridMode = GridModeOffGrid
	return nil
}

// Fail aborts the plan from any state.
func (p *BlackStartPlan) Fail() { p.State = PlanFailed }

// RestoreOrder returns load IDs in the order they should be restored (critical first).
func (p *BlackStartPlan) RestoreOrder() []string {
	out := make([]string, len(p.loadOrder))
	copy(out, p.loadOrder)
	return out
}

// ConnectedLoads returns the loads currently energised.
func (p *BlackStartPlan) ConnectedLoads() []Load {
	var out []Load
	for _, l := range p.Loads {
		if l.Status == LoadConnected {
			out = append(out, l)
		}
	}
	return out
}
