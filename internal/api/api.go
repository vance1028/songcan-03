// Package api puts the board behind HTTP.
//
// The service has no authentication of its own: the X-Operator header is only
// there so the books can say who did something. It is meant for local and
// in-container use.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"

	"songcan/internal/dispatch"
	"songcan/internal/errs"
	"songcan/internal/model"
	"songcan/internal/queue"
	"songcan/internal/report"
	"songcan/internal/settle"
	"songcan/internal/store"
	"songcan/internal/sweep"
)

// Deps is what the server needs.
type Deps struct {
	Store    *store.Store
	Dispatch *dispatch.Service
	Sweep    *sweep.Service
	Settle   *settle.Service
	Report   *report.Service
	Logger   *log.Logger
}

// Server answers the requests.
type Server struct {
	deps Deps
	mux  *http.ServeMux
}

// New builds a server.
func New(deps Deps) *Server {
	s := &Server{deps: deps, mux: http.NewServeMux()}
	s.routes()
	return s
}

// ServeHTTP answers one request, turning a panic into a 500.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			if s.deps.Logger != nil {
				s.deps.Logger.Printf("panic serving %s %s: %v", r.Method, r.URL.Path, rec)
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"code":   string(errs.CodeBadRequest),
				"detail": "the board could not answer that",
			})
		}
	}()
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.healthz)
	s.mux.HandleFunc("GET /api/zones", s.listZones)
	s.mux.HandleFunc("GET /api/zones/{id}", s.getZone)
	s.mux.HandleFunc("GET /api/shops", s.listShops)
	s.mux.HandleFunc("GET /api/shops/{id}", s.getShop)
	s.mux.HandleFunc("GET /api/riders", s.listRiders)
	s.mux.HandleFunc("GET /api/riders/{id}", s.getRider)
	s.mux.HandleFunc("GET /api/riders/{id}/route", s.getRoute)
	s.mux.HandleFunc("GET /api/orders", s.listOrders)
	s.mux.HandleFunc("GET /api/orders/{id}", s.getOrder)
	s.mux.HandleFunc("GET /api/queue", s.getQueue)
	s.mux.HandleFunc("GET /api/report/overview", s.overview)
	s.mux.HandleFunc("GET /api/report/zones", s.reportZones)
	s.mux.HandleFunc("GET /api/report/shops", s.reportShops)
	s.mux.HandleFunc("GET /api/report/riders", s.reportRiders)
	s.mux.HandleFunc("GET /api/report/hours", s.hours)
	s.mux.HandleFunc("GET /api/report/late", s.late)
	s.mux.HandleFunc("GET /api/report/cancelled", s.cancelled)
	s.mux.HandleFunc("GET /api/report/settle", s.settleDay)
	s.mux.HandleFunc("GET /api/report/sheets", s.sheets)
	s.mux.HandleFunc("POST /api/orders", s.place)
	s.mux.HandleFunc("POST /api/orders/{id}/assign", s.assign)
	s.mux.HandleFunc("POST /api/orders/{id}/pickup", s.pickUp)
	s.mux.HandleFunc("POST /api/orders/{id}/deliver", s.deliver)
	s.mux.HandleFunc("POST /api/orders/{id}/cancel", s.cancel)
	s.mux.HandleFunc("POST /api/sweep", s.runSweep)
}

func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) listZones(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, zoneViews(s.deps.Store.ListZones()))
}

func (s *Server) getZone(w http.ResponseWriter, r *http.Request) {
	zone, err := s.deps.Store.Zone(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, zoneView(zone))
}

func (s *Server) listShops(w http.ResponseWriter, r *http.Request) {
	filter := store.ShopFilter{
		ZoneID: r.URL.Query().Get("zone_id"),
		State:  model.ShopState(r.URL.Query().Get("state")),
		Taking: r.URL.Query().Get("taking") == "1",
	}
	writeJSON(w, http.StatusOK, shopViews(s.deps.Store.ListShops(filter)))
}

func (s *Server) getShop(w http.ResponseWriter, r *http.Request) {
	shop, err := s.deps.Store.Shop(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, shopView(shop))
}

func (s *Server) listRiders(w http.ResponseWriter, r *http.Request) {
	filter := store.RiderFilter{
		ZoneID:  r.URL.Query().Get("zone_id"),
		State:   model.RiderState(r.URL.Query().Get("state")),
		OnDuty:  r.URL.Query().Get("on_duty") == "1",
		HasRoom: r.URL.Query().Get("has_room") == "1",
	}
	writeJSON(w, http.StatusOK, riderViews(s.deps.Store.ListRiders(filter)))
}

func (s *Server) getRider(w http.ResponseWriter, r *http.Request) {
	rider, err := s.deps.Store.Rider(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, riderView(rider))
}

func (s *Server) getRoute(w http.ResponseWriter, r *http.Request) {
	held, err := s.deps.Dispatch.RouteOf(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"rider_id":   held.RiderID,
		"stops":      stopViews(held.Stops),
		"count":      held.Len(),
		"in_order":   held.InDueOrder(),
		"duplicates": held.Duplicates(),
		"orders":     stringsOrEmpty(held.Orders()),
	})
}

func (s *Server) listOrders(w http.ResponseWriter, r *http.Request) {
	filter := store.OrderFilter{
		ShopID:  r.URL.Query().Get("shop_id"),
		ZoneID:  r.URL.Query().Get("zone_id"),
		RiderID: r.URL.Query().Get("rider_id"),
		State:   model.OrderState(r.URL.Query().Get("state")),
		Open:    r.URL.Query().Get("open") == "1",
		Waiting: r.URL.Query().Get("waiting") == "1",
	}
	writeJSON(w, http.StatusOK, orderViews(s.deps.Store.ListOrders(filter), s.deps.Store.Now()))
}

func (s *Server) getOrder(w http.ResponseWriter, r *http.Request) {
	order, err := s.deps.Store.Order(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, orderView(order, s.deps.Store.Now()))
}

func (s *Server) getQueue(w http.ResponseWriter, _ *http.Request) {
	entries := s.deps.Sweep.Queue()
	writeJSON(w, http.StatusOK, map[string]any{
		"entries":       entryViews(entries),
		"count":         len(entries),
		"ids":           stringsOrEmpty(queue.IDs(entries)),
		"sorted":        queue.Sorted(entries),
		"tiers_grouped": queue.TiersGrouped(entries),
	})
}

func (s *Server) overview(w http.ResponseWriter, _ *http.Request) {
	out, err := s.deps.Report.Overview()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) reportZones(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.deps.Report.Zones())
}

func (s *Server) reportShops(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.deps.Report.Shops())
}

func (s *Server) reportRiders(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.deps.Report.Riders())
}

func (s *Server) hours(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.deps.Report.Hours())
}

func (s *Server) late(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, entryViews(s.deps.Report.Late()))
}

func (s *Server) cancelled(w http.ResponseWriter, _ *http.Request) {
	rows := s.deps.Report.Cancelled()
	writeJSON(w, http.StatusOK, map[string]any{
		"rows":  rows,
		"kinds": report.Kinds(rows),
	})
}

func (s *Server) settleDay(w http.ResponseWriter, r *http.Request) {
	operator := r.Header.Get("X-Operator")
	if operator == "" {
		operator = "board"
	}
	run, err := s.deps.Settle.Day(operator)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) sheets(w http.ResponseWriter, r *http.Request) {
	operator := r.Header.Get("X-Operator")
	if operator == "" {
		operator = "board"
	}
	sheets, err := s.deps.Settle.Sheets(operator)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sheets)
}

func (s *Server) place(w http.ResponseWriter, r *http.Request) {
	operator, ok := operatorOf(w, r)
	if !ok {
		return
	}
	var body dispatch.Order
	if err := readJSON(r, &body); err != nil {
		writeErr(w, err)
		return
	}
	body.Operator = operator
	order, err := s.deps.Dispatch.Place(body)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, orderView(order, s.deps.Store.Now()))
}

func (s *Server) assign(w http.ResponseWriter, r *http.Request) {
	operator, ok := operatorOf(w, r)
	if !ok {
		return
	}
	assignment, err := s.deps.Dispatch.Assign(r.PathValue("id"), operator)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, assignment)
}

func (s *Server) pickUp(w http.ResponseWriter, r *http.Request) {
	if _, ok := operatorOf(w, r); !ok {
		return
	}
	order, err := s.deps.Dispatch.PickUp(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, orderView(order, s.deps.Store.Now()))
}

func (s *Server) deliver(w http.ResponseWriter, r *http.Request) {
	if _, ok := operatorOf(w, r); !ok {
		return
	}
	order, err := s.deps.Dispatch.Deliver(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, orderView(order, s.deps.Store.Now()))
}

func (s *Server) cancel(w http.ResponseWriter, r *http.Request) {
	if _, ok := operatorOf(w, r); !ok {
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, err)
		return
	}
	order, err := s.deps.Dispatch.Cancel(r.PathValue("id"), errs.Code(body.Code))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, orderView(order, s.deps.Store.Now()))
}

func (s *Server) runSweep(w http.ResponseWriter, r *http.Request) {
	operator, ok := operatorOf(w, r)
	if !ok {
		return
	}
	most := model.MaxLoad
	if text := r.URL.Query().Get("most"); text != "" {
		n, err := strconv.Atoi(text)
		if err != nil {
			writeErr(w, errs.New(errs.CodeBadRequest, "sweep: %q is not a number of orders", text))
			return
		}
		most = n
	}
	round, err := s.deps.Dispatch.Sweep(operator, most)
	if err != nil {
		writeErr(w, err)
		return
	}
	look, err := s.deps.Sweep.Run(operator)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"round": round,
		"city":  look,
	})
}

func operatorOf(w http.ResponseWriter, r *http.Request) (string, bool) {
	operator := r.Header.Get("X-Operator")
	if operator == "" {
		writeErr(w, errs.New(errs.CodeNoOperator, "this call needs an X-Operator header"))
		return "", false
	}
	return operator, true
}

func readJSON(r *http.Request, into any) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "read the body")
	}
	if len(body) == 0 {
		return errs.New(errs.CodeBadRequest, "the body is empty")
	}
	if err := json.Unmarshal(body, into); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "read the body as JSON")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(body)
}

func writeErr(w http.ResponseWriter, err error) {
	code := errs.CodeOf(err)
	writeJSON(w, statusOf(code), map[string]string{
		"code":   string(code),
		"detail": errs.DetailOf(err),
	})
}

func statusOf(code errs.Code) int {
	switch code {
	case errs.CodeZoneNotFound, errs.CodeShopNotFound, errs.CodeRiderNotFound, errs.CodeOrderNotFound:
		return http.StatusNotFound
	case errs.CodeShopClosed, errs.CodeRiderOffline, errs.CodeRiderFull, errs.CodeOutOfRange,
		errs.CodeAlreadyPlaced, errs.CodeAlreadySealed, errs.CodeNoRider:
		return http.StatusConflict
	default:
		return http.StatusBadRequest
	}
}

// Listen starts the server on an address.
func Listen(addr string, deps Deps) error {
	server := &http.Server{Addr: addr, Handler: New(deps)}
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return errs.Wrap(errs.CodeBadRequest, err, "listen on %s", addr)
	}
	return nil
}

func stringsOrEmpty(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
