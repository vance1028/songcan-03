package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"songcan/internal/api"
	"songcan/internal/dispatch"
	"songcan/internal/report"
	"songcan/internal/seed"
	"songcan/internal/settle"
	"songcan/internal/sweep"
)

func server(t *testing.T) *api.Server {
	t.Helper()
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration board: %v", err)
	}
	sweeps := sweep.New(st)
	settles := settle.New(st)
	return api.New(api.Deps{
		Store:    st,
		Dispatch: dispatch.New(st),
		Sweep:    sweeps,
		Settle:   settles,
		Report:   report.New(st, sweeps, settles),
	})
}

func get(t *testing.T, s *api.Server, path string, into any) int {
	t.Helper()
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if into != nil && rec.Code < 400 {
		if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
			t.Fatalf("read %s as JSON: %v (%s)", path, err, rec.Body.String())
		}
	}
	return rec.Code
}

func post(t *testing.T, s *api.Server, path, operator, body string, into any) (int, string) {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("{}")
	} else {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(http.MethodPost, path, reader)
	if operator != "" {
		req.Header.Set("X-Operator", operator)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if into != nil && rec.Code < 400 {
		if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
			t.Fatalf("read %s as JSON: %v (%s)", path, err, rec.Body.String())
		}
	}
	return rec.Code, rec.Body.String()
}

func TestHealthz(t *testing.T) {
	var body map[string]string
	if code := get(t, server(t), "/healthz", &body); code != http.StatusOK {
		t.Fatalf("GET /healthz answered %d", code)
	}
	if body["status"] != "ok" {
		t.Errorf("GET /healthz said %q", body["status"])
	}
}

func TestZoneRoutes(t *testing.T) {
	s := server(t)

	var zones []map[string]any
	if code := get(t, s, "/api/zones", &zones); code != http.StatusOK {
		t.Fatalf("GET /api/zones answered %d", code)
	}
	if len(zones) != 5 {
		t.Errorf("%d zone(s), want 5", len(zones))
	}
	if zones[0]["id"] != "Z-01" {
		t.Errorf("the first zone is %v, want Z-01", zones[0]["id"])
	}

	var zone map[string]any
	if code := get(t, s, "/api/zones/Z-03", &zone); code != http.StatusOK {
		t.Fatalf("GET /api/zones/Z-03 answered %d", code)
	}
	if zone["name"] != "钟楼东" {
		t.Errorf("Z-03 is called %v", zone["name"])
	}
	if code := get(t, s, "/api/zones/Z-99", nil); code != http.StatusNotFound {
		t.Errorf("GET /api/zones/Z-99 answered %d, want 404", code)
	}
}

func TestShopAndRiderRoutes(t *testing.T) {
	s := server(t)

	var shops []map[string]any
	if code := get(t, s, "/api/shops", &shops); code != http.StatusOK {
		t.Fatalf("GET /api/shops answered %d", code)
	}
	if len(shops) != 9 {
		t.Errorf("%d shop(s), want 9", len(shops))
	}

	var taking []map[string]any
	if code := get(t, s, "/api/shops?taking=1", &taking); code != http.StatusOK {
		t.Fatalf("GET /api/shops?taking=1 answered %d", code)
	}
	if len(taking) != 8 {
		t.Errorf("%d shop(s) taking orders, want 8", len(taking))
	}

	var riders []map[string]any
	if code := get(t, s, "/api/riders?on_duty=1&has_room=1", &riders); code != http.StatusOK {
		t.Fatalf("GET /api/riders answered %d", code)
	}
	if len(riders) != 3 {
		t.Errorf("%d rider(s) on duty with room, want 3", len(riders))
	}

	if code := get(t, s, "/api/shops/S-999", nil); code != http.StatusNotFound {
		t.Errorf("GET /api/shops/S-999 answered %d, want 404", code)
	}
	if code := get(t, s, "/api/riders/R-99", nil); code != http.StatusNotFound {
		t.Errorf("GET /api/riders/R-99 answered %d, want 404", code)
	}
}

func TestRouteRoute(t *testing.T) {
	var body struct {
		RiderID    string           `json:"rider_id"`
		Stops      []map[string]any `json:"stops"`
		Count      int              `json:"count"`
		InOrder    bool             `json:"in_order"`
		Duplicates int              `json:"duplicates"`
		Orders     []string         `json:"orders"`
	}
	if code := get(t, server(t), "/api/riders/R-03/route", &body); code != http.StatusOK {
		t.Fatalf("GET /api/riders/R-03/route answered %d", code)
	}
	if body.Count != 4 || len(body.Stops) != 4 {
		t.Errorf("R-03's route holds %d stop(s), want 4", body.Count)
	}
	if !body.InOrder {
		t.Error("R-03's route is not in due order")
	}
	if body.Duplicates != 0 {
		t.Errorf("R-03's route holds %d duplicated stop(s)", body.Duplicates)
	}
	if len(body.Orders) != 2 {
		t.Errorf("R-03's route covers %d order(s), want 2", len(body.Orders))
	}
}

func TestOrderRoutes(t *testing.T) {
	s := server(t)

	var orders []map[string]any
	if code := get(t, s, "/api/orders", &orders); code != http.StatusOK {
		t.Fatalf("GET /api/orders answered %d", code)
	}
	if len(orders) != 18 {
		t.Errorf("%d order(s), want 18", len(orders))
	}

	var waiting []map[string]any
	if code := get(t, s, "/api/orders?waiting=1", &waiting); code != http.StatusOK {
		t.Fatalf("GET /api/orders?waiting=1 answered %d", code)
	}
	if len(waiting) != 6 {
		t.Errorf("%d waiting order(s), want 6", len(waiting))
	}

	var order map[string]any
	if code := get(t, s, "/api/orders/O-0013", &order); code != http.StatusOK {
		t.Fatalf("GET /api/orders/O-0013 answered %d", code)
	}
	if order["tier_label"] != "已超时" {
		t.Errorf("O-0013 is %v, want 已超时", order["tier_label"])
	}
	if code := get(t, s, "/api/orders/O-9999", nil); code != http.StatusNotFound {
		t.Errorf("GET /api/orders/O-9999 answered %d, want 404", code)
	}
}

func TestQueueRoute(t *testing.T) {
	var body struct {
		Entries      []map[string]any `json:"entries"`
		Count        int              `json:"count"`
		IDs          []string         `json:"ids"`
		Sorted       bool             `json:"sorted"`
		TiersGrouped bool             `json:"tiers_grouped"`
	}
	if code := get(t, server(t), "/api/queue", &body); code != http.StatusOK {
		t.Fatalf("GET /api/queue answered %d", code)
	}
	if body.Count != 6 {
		t.Fatalf("the queue holds %d entry(ies), want 6", body.Count)
	}
	want := []string{"O-0013", "O-0009", "O-0010", "O-0011", "O-0014", "O-0012"}
	if strings.Join(body.IDs, ",") != strings.Join(want, ",") {
		t.Errorf("the queue came out %s, want %s",
			strings.Join(body.IDs, ","), strings.Join(want, ","))
	}
	if !body.Sorted {
		t.Error("the queue is not in the order the board hands orders out in")
	}
	if !body.TiersGrouped {
		t.Error("the tiers do not each form one unbroken run")
	}
}

func TestOverviewRoute(t *testing.T) {
	var body struct {
		Zones      int `json:"zones"`
		Orders     int `json:"orders"`
		Waiting    int `json:"waiting"`
		Room       int `json:"room"`
		ShortZones int `json:"short_zones"`
	}
	if code := get(t, server(t), "/api/report/overview", &body); code != http.StatusOK {
		t.Fatalf("GET /api/report/overview answered %d", code)
	}
	if body.Zones != 5 || body.Orders != 18 || body.Waiting != 6 ||
		body.Room != 13 || body.ShortZones != 1 {
		t.Errorf("the overview came out %+v", body)
	}
}

func TestReportRoutes(t *testing.T) {
	s := server(t)

	for _, c := range []struct {
		path string
		want int
	}{
		{"/api/report/zones", 5},
		{"/api/report/shops", 9},
		{"/api/report/riders", 6},
		{"/api/report/hours", 3},
		{"/api/report/late", 5},
	} {
		var rows []map[string]any
		if code := get(t, s, c.path, &rows); code != http.StatusOK {
			t.Fatalf("GET %s answered %d", c.path, code)
		}
		if len(rows) != c.want {
			t.Errorf("GET %s gave %d row(s), want %d", c.path, len(rows), c.want)
		}
	}
}

func TestCancelledRoute(t *testing.T) {
	var body struct {
		Rows []struct {
			Code  string `json:"code"`
			Count int    `json:"count"`
		} `json:"rows"`
		Kinds int `json:"kinds"`
	}
	if code := get(t, server(t), "/api/report/cancelled", &body); code != http.StatusOK {
		t.Fatalf("GET /api/report/cancelled answered %d", code)
	}
	if body.Kinds != 3 {
		t.Errorf("the board was cancelled for %d reason(s), want 3", body.Kinds)
	}
	if len(body.Rows) != 3 {
		t.Fatalf("the tally holds %d row(s), want 3", len(body.Rows))
	}
	if body.Rows[0].Code != "SHOP_CLOSED" || body.Rows[0].Count != 2 {
		t.Errorf("the worst reason is %s at %d, want SHOP_CLOSED at 2",
			body.Rows[0].Code, body.Rows[0].Count)
	}
}

func TestSettleRoutes(t *testing.T) {
	s := server(t)

	var run struct {
		Orders  int `json:"orders"`
		Settled int `json:"settled"`
		PayFen  int `json:"pay_fen"`
		Refused []struct {
			OrderID string `json:"order_id"`
			Code    string `json:"code"`
		} `json:"refused"`
	}
	if code := get(t, s, "/api/report/settle", &run); code != http.StatusOK {
		t.Fatalf("GET /api/report/settle answered %d", code)
	}
	if run.Orders != 5 || run.Settled != 4 || run.PayFen != 2240 {
		t.Errorf("the run came out orders %d / settled %d / pay %d, want 5 / 4 / 2240",
			run.Orders, run.Settled, run.PayFen)
	}
	if len(run.Refused) != 1 || run.Refused[0].OrderID != "O-0005" {
		t.Errorf("the run refused %v, want just O-0005", run.Refused)
	}

	var sheets []map[string]any
	if code := get(t, s, "/api/report/sheets", &sheets); code != http.StatusOK {
		t.Fatalf("GET /api/report/sheets answered %d", code)
	}
	if len(sheets) != 2 {
		t.Errorf("%d sheet(s), want 2", len(sheets))
	}
}

func TestPlaceOverHTTP(t *testing.T) {
	s := server(t)

	var order map[string]any
	code, body := post(t, s, "/api/orders", "客服甲",
		`{"shop_id":"S-001","zone_id":"Z-02","food_fen":3000,"fee_fen":400}`, &order)
	if code != http.StatusCreated {
		t.Fatalf("POST /api/orders answered %d: %s", code, body)
	}
	if order["id"] != "O-0019" {
		t.Errorf("the new order is %v, want O-0019", order["id"])
	}
	if order["state"] != "waiting" {
		t.Errorf("the new order is %v, want waiting", order["state"])
	}

	if code, _ := post(t, s, "/api/orders", "",
		`{"shop_id":"S-001","zone_id":"Z-02","food_fen":3000}`, nil); code != http.StatusBadRequest {
		t.Errorf("POST /api/orders with no operator answered %d, want 400", code)
	}
	if code, _ := post(t, s, "/api/orders", "客服甲",
		`{"shop_id":"S-007","zone_id":"Z-05","food_fen":3000}`, nil); code != http.StatusConflict {
		t.Errorf("POST /api/orders at a closed shop answered %d, want 409", code)
	}
	if code, _ := post(t, s, "/api/orders", "客服甲", "not json", nil); code != http.StatusBadRequest {
		t.Errorf("POST /api/orders with nonsense answered %d, want 400", code)
	}
}

func TestAssignOverHTTP(t *testing.T) {
	s := server(t)

	var assignment struct {
		OrderID string   `json:"order_id"`
		RiderID string   `json:"rider_id"`
		Stops   int      `json:"stops"`
		Route   []string `json:"route"`
	}
	code, body := post(t, s, "/api/orders/O-0009/assign", "调度员甲", "", &assignment)
	if code != http.StatusOK {
		t.Fatalf("POST /api/orders/O-0009/assign answered %d: %s", code, body)
	}
	if assignment.RiderID != "R-01" {
		t.Errorf("O-0009 went to %s, want R-01", assignment.RiderID)
	}
	if assignment.Stops != 4 {
		t.Errorf("R-01's route holds %d stop(s), want 4", assignment.Stops)
	}
	want := "O-0009 取餐@Z-01 | O-0009 送达@Z-01 | O-0006 取餐@Z-02 | O-0006 送达@Z-02"
	if strings.Join(assignment.Route, " | ") != want {
		t.Errorf("R-01's route came out\n  %s\nwant\n  %s",
			strings.Join(assignment.Route, " | "), want)
	}

	if code, _ := post(t, s, "/api/orders/O-0009/assign", "", "", nil); code != http.StatusBadRequest {
		t.Errorf("assigning with no operator answered %d, want 400", code)
	}
	if code, _ := post(t, s, "/api/orders/O-0001/assign", "调度员甲", "", nil); code != http.StatusConflict {
		t.Errorf("assigning a delivered order answered %d, want 409", code)
	}
}

func TestPickUpDeliverAndCancelOverHTTP(t *testing.T) {
	s := server(t)

	var order map[string]any
	if code, body := post(t, s, "/api/orders/O-0007/pickup", "调度员甲", "", &order); code != http.StatusOK {
		t.Fatalf("POST pickup answered %d: %s", code, body)
	}
	if order["state"] != "picked_up" {
		t.Errorf("O-0007 is %v, want picked_up", order["state"])
	}
	if code, body := post(t, s, "/api/orders/O-0007/deliver", "调度员甲", "", &order); code != http.StatusOK {
		t.Fatalf("POST deliver answered %d: %s", code, body)
	}
	if order["state"] != "delivered" {
		t.Errorf("O-0007 is %v, want delivered", order["state"])
	}

	if code, body := post(t, s, "/api/orders/O-0011/cancel", "调度员甲",
		`{"code":"SHOP_CLOSED"}`, &order); code != http.StatusOK {
		t.Fatalf("POST cancel answered %d: %s", code, body)
	}
	if order["state"] != "cancelled" || order["code"] != "SHOP_CLOSED" {
		t.Errorf("O-0011 is %v with %v, want cancelled with SHOP_CLOSED", order["state"], order["code"])
	}
	if code, _ := post(t, s, "/api/orders/O-0012/cancel", "调度员甲",
		`{"code":"NONSENSE"}`, nil); code != http.StatusBadRequest {
		t.Errorf("cancelling with an unknown reason answered %d, want 400", code)
	}
}

func TestSweepOverHTTP(t *testing.T) {
	s := server(t)

	var body struct {
		Round struct {
			Asked       int `json:"asked"`
			Handed      int `json:"handed"`
			Left        int `json:"left"`
			Assignments []struct {
				OrderID string `json:"order_id"`
			} `json:"assignments"`
		} `json:"round"`
		City struct {
			Waiting         int            `json:"waiting"`
			Room            int            `json:"room"`
			ShortZones      int            `json:"short_zones"`
			WaitingByZone   map[string]int `json:"waiting_by_zone"`
			CurveByZoneHour map[string]int `json:"curve_by_zone_hour"`
			Zones           []struct {
				ZoneID string `json:"zone_id"`
			} `json:"zones"`
		} `json:"city"`
	}
	code, raw := post(t, s, "/api/sweep?most=3", "调度员甲", "", &body)
	if code != http.StatusOK {
		t.Fatalf("POST /api/sweep answered %d: %s", code, raw)
	}
	if body.Round.Asked != 6 || body.Round.Handed != 3 || body.Round.Left != 3 {
		t.Errorf("the round came out asked %d / handed %d / left %d, want 6 / 3 / 3",
			body.Round.Asked, body.Round.Handed, body.Round.Left)
	}
	want := []string{"O-0013", "O-0009", "O-0010"}
	for i, id := range want {
		if body.Round.Assignments[i].OrderID != id {
			t.Errorf("handing out %d was %s, want %s",
				i+1, body.Round.Assignments[i].OrderID, id)
		}
	}
	if len(body.City.Zones) != 5 {
		t.Errorf("the city sweep covered %d zone(s), want 5", len(body.City.Zones))
	}
	if len(body.City.WaitingByZone) != 5 {
		t.Errorf("the city sweep tallied %d zone(s), want 5", len(body.City.WaitingByZone))
	}
	if len(body.City.CurveByZoneHour) != 120 {
		t.Errorf("the city's hourly curve holds %d place(s), want 120",
			len(body.City.CurveByZoneHour))
	}

	if code, _ := post(t, s, "/api/sweep", "", "", nil); code != http.StatusBadRequest {
		t.Errorf("a sweep with no operator answered %d, want 400", code)
	}
	if code, _ := post(t, s, "/api/sweep?most=nonsense", "调度员甲", "", nil); code != http.StatusBadRequest {
		t.Errorf("a sweep of nonsense many answered %d, want 400", code)
	}
}

func TestListShapesAreAlwaysArrays(t *testing.T) {
	s := server(t)
	for _, path := range []string{
		"/api/zones?", "/api/shops?zone_id=Z-99", "/api/riders?zone_id=Z-99",
		"/api/orders?zone_id=Z-99", "/api/report/late",
	} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s answered %d", path, rec.Code)
		}
		if body := strings.TrimSpace(rec.Body.String()); !strings.HasPrefix(body, "[") {
			t.Errorf("GET %s rendered as %s, want an array", path, body)
		}
	}
}
