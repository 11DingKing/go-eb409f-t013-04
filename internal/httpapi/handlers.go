// Package httpapi exposes the microgrid black-start service over a JSON HTTP API.
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"ejina-microgrid/internal/app"
	"ejina-microgrid/internal/domain"
)

// Server is the HTTP front-end for the application service.
type Server struct {
	svc *app.Service
	mux *http.ServeMux
}

// NewServer builds a server with all routes registered.
func NewServer(svc *app.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.healthz)
	s.mux.HandleFunc("GET /plans", s.listPlans)
	s.mux.HandleFunc("POST /plans", s.createPlan)
	s.mux.HandleFunc("GET /plans/{id}", s.getPlan)
	s.mux.HandleFunc("POST /plans/{id}/initiate", s.initiatePlan)
	s.mux.HandleFunc("POST /plans/{id}/form-storage", s.formStorage)
	s.mux.HandleFunc("POST /plans/{id}/form-island", s.formIsland)
	s.mux.HandleFunc("POST /plans/{id}/loads/{loadID}/restore", s.restoreLoad)
	s.mux.HandleFunc("POST /plans/{id}/loads/{loadID}/shed", s.shedLoad)
	s.mux.HandleFunc("POST /plans/{id}/pause", s.pause)
	s.mux.HandleFunc("POST /plans/{id}/resume", s.resume)
	s.mux.HandleFunc("POST /plans/{id}/begin-reconnect", s.beginReconnect)
	s.mux.HandleFunc("POST /plans/{id}/complete-reconnect", s.completeReconnect)
	s.mux.HandleFunc("POST /plans/{id}/fail-reconnect", s.failReconnect)
	s.mux.HandleFunc("POST /plans/{id}/fail", s.fail)
	s.mux.HandleFunc("POST /plans/{id}/tick-soc", s.tickSOC)
	s.mux.HandleFunc("POST /plans/{id}/tick-alarm", s.tickAlarm)
	s.mux.HandleFunc("POST /plans/{id}/inspect", s.inspect)
	s.mux.HandleFunc("GET /plans/{id}/work-orders", s.workOrdersForPlan)
	s.mux.HandleFunc("GET /plans/{id}/inspections", s.inspectionsForPlan)
	s.mux.HandleFunc("POST /work-orders/{id}/report", s.reportWorkOrder)
	s.mux.HandleFunc("POST /work-orders/{id}/schedule-repair", s.scheduleRepair)
	s.mux.HandleFunc("POST /work-orders/{id}/resolve", s.resolveWorkOrder)
	s.mux.HandleFunc("POST /work-orders/{id}/cancel", s.cancelWorkOrder)
}

// ServeHTTP dispatches to the registered routes.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

// Handler returns the underlying mux for use with http.Server.
func (s *Server) Handler() http.Handler { return s.mux }

type okResponse struct {
	OK bool `json:"ok"`
}

type errorResponse struct {
	Error string `json:"error"`
}

type tickAlarmResponse struct {
	Alarmed bool    `json:"alarmed"`
	TempC   float64 `json:"temp_c"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	writeJSON(w, mapError(err), errorResponse{Error: err.Error()})
}

func decodeJSON(r *http.Request, v any) error {
	if r.Body == nil {
		return nil
	}
	return json.NewDecoder(r.Body).Decode(v)
}

func mapError(err error) int {
	switch {
	case errors.Is(err, app.ErrNotFound), errors.Is(err, domain.ErrUnknownLoad):
		return http.StatusNotFound
	case errors.Is(err, app.ErrConflict),
		errors.Is(err, domain.ErrInvalidTransition),
		errors.Is(err, domain.ErrSLABreach),
		errors.Is(err, domain.ErrActiveAlarm),
		errors.Is(err, domain.ErrSOCInsufficient),
		errors.Is(err, domain.ErrCriticalLoad),
		errors.Is(err, domain.ErrNotConnected),
		errors.Is(err, domain.ErrAlreadyConnected),
		errors.Is(err, domain.ErrStorageFaulted),
		errors.Is(err, domain.ErrSyncOutOfRange):
		return http.StatusConflict
	case errors.Is(err, app.ErrBadRequest):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) listPlans(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.ListPlans())
}

func (s *Server) createPlan(w http.ResponseWriter, r *http.Request) {
	var req app.CreatePlanRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}
	plan, err := s.svc.CreatePlan(req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, plan)
}

func (s *Server) getPlan(w http.ResponseWriter, r *http.Request) {
	plan, err := s.svc.GetPlan(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (s *Server) initiatePlan(w http.ResponseWriter, r *http.Request) {
	var body struct {
		FaultAt time.Time `json:"fault_at"`
	}
	_ = decodeJSON(r, &body)
	if err := s.svc.InitiatePlan(r.PathValue("id"), body.FaultAt); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) formStorage(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.FormStorage(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) formIsland(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.FormIsland(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) restoreLoad(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.RestoreLoad(r.PathValue("id"), r.PathValue("loadID")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) shedLoad(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.ShedLoad(r.PathValue("id"), r.PathValue("loadID")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) pause(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.PauseAlarm(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) resume(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.Resume(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) beginReconnect(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.BeginReconnect(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) completeReconnect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SyncParams domain.SyncParams `json:"sync_params"`
	}
	_ = decodeJSON(r, &body)
	if err := s.svc.CompleteReconnect(r.PathValue("id"), body.SyncParams); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) failReconnect(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.FailReconnect(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.Fail(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) tickSOC(w http.ResponseWriter, r *http.Request) {
	su, err := s.svc.TickSOC(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, su)
}

func (s *Server) tickAlarm(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TempC float64 `json:"temp_c"`
	}
	_ = decodeJSON(r, &body)
	alarmed, err := s.svc.TickAlarm(r.PathValue("id"), body.TempC)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tickAlarmResponse{Alarmed: alarmed, TempC: body.TempC})
}

func (s *Server) inspect(w http.ResponseWriter, r *http.Request) {
	var req app.InspectRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}
	rec, err := s.svc.Inspect(r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) workOrdersForPlan(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.WorkOrdersForPlan(r.PathValue("id")))
}

func (s *Server) inspectionsForPlan(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.InspectionsForPlan(r.PathValue("id")))
}

func (s *Server) reportWorkOrder(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.ReportWorkOrder(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) scheduleRepair(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.ScheduleRepair(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) resolveWorkOrder(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.ResolveWorkOrder(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) cancelWorkOrder(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.CancelWorkOrder(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}
