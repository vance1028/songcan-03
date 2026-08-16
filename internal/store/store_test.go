package store_test

import (
	"testing"

	"songcan/internal/errs"
	"songcan/internal/model"
	"songcan/internal/store"
)

func fresh() *store.Store {
	return store.New(model.At(2026, 8, 16, 12, 30))
}

func TestNowAndSetNow(t *testing.T) {
	st := fresh()
	if got := model.Stamp(st.Now()); got != "2026-08-16 12:30" {
		t.Errorf("the books are kept at %q", got)
	}
	st.SetNow(model.At(2026, 8, 16, 18, 0))
	if got := model.Stamp(st.Now()); got != "2026-08-16 18:00" {
		t.Errorf("after moving, the books are kept at %q", got)
	}
}

func TestNextOrderID(t *testing.T) {
	st := fresh()
	if got := st.NextOrderID(); got != "O-0001" {
		t.Errorf("the first identifier is %q, want O-0001", got)
	}
	if got := st.NextOrderID(); got != "O-0002" {
		t.Errorf("the second identifier is %q, want O-0002", got)
	}

	st.SetNextOrder(18)
	if got := st.NextOrderID(); got != "O-0019" {
		t.Errorf("after 18 are taken the next is %q, want O-0019", got)
	}
	// Telling it about fewer than it has handed out changes nothing.
	st.SetNextOrder(3)
	if got := st.NextOrderID(); got != "O-0020" {
		t.Errorf("the next is %q, want O-0020", got)
	}
}

func TestZonesAreInRingOrder(t *testing.T) {
	st := fresh()
	for _, zone := range []model.Zone{
		{ID: "Z-05", Index: 8},
		{ID: "Z-01", Index: 1},
		{ID: "Z-03", Index: 3},
	} {
		if err := st.PutZone(zone); err != nil {
			t.Fatalf("put %s: %v", zone.ID, err)
		}
	}

	got := st.ListZones()
	if len(got) != 3 {
		t.Fatalf("%d zone(s), want 3", len(got))
	}
	for i, want := range []string{"Z-01", "Z-03", "Z-05"} {
		if got[i].ID != want {
			t.Errorf("zone %d is %s, want %s", i+1, got[i].ID, want)
		}
	}

	if _, err := st.Zone("Z-09"); err == nil {
		t.Error("a zone that is not on the books was handed over")
	} else if !errs.Missing(err) {
		t.Errorf("reading a missing zone gave %v", err)
	}
	if err := st.PutZone(model.Zone{}); err == nil {
		t.Error("a zone with no identifier was accepted")
	}
}

func TestShopFilters(t *testing.T) {
	st := fresh()
	for _, shop := range []model.Shop{
		{ID: "S-001", ZoneID: "Z-01", State: model.ShopOpen},
		{ID: "S-002", ZoneID: "Z-01", State: model.ShopClosed2},
		{ID: "S-003", ZoneID: "Z-02", State: model.ShopBusy},
	} {
		if err := st.PutShop(shop); err != nil {
			t.Fatalf("put %s: %v", shop.ID, err)
		}
	}

	if got := st.ListShops(store.ShopFilter{}); len(got) != 3 {
		t.Errorf("%d shop(s) altogether, want 3", len(got))
	}
	if got := st.ListShops(store.ShopFilter{ZoneID: "Z-01"}); len(got) != 2 {
		t.Errorf("%d shop(s) in Z-01, want 2", len(got))
	}
	if got := st.ListShops(store.ShopFilter{Taking: true}); len(got) != 2 {
		t.Errorf("%d shop(s) taking orders, want 2", len(got))
	}
	if got := st.ListShops(store.ShopFilter{State: model.ShopBusy}); len(got) != 1 {
		t.Errorf("%d busy shop(s), want 1", len(got))
	}
	if _, err := st.Shop("S-009"); err == nil {
		t.Error("a shop that is not on the books was handed over")
	}
	if err := st.PutShop(model.Shop{}); err == nil {
		t.Error("a shop with no identifier was accepted")
	}
}

func TestRiderFilters(t *testing.T) {
	st := fresh()
	for _, rider := range []model.Rider{
		{ID: "R-01", ZoneID: "Z-01", State: model.RiderIdle, Cap: 4},
		{ID: "R-02", ZoneID: "Z-01", State: model.RiderRiding, Load: 2, Cap: 2},
		{ID: "R-03", ZoneID: "Z-02", State: model.RiderOff, Cap: 5},
	} {
		if err := st.PutRider(rider); err != nil {
			t.Fatalf("put %s: %v", rider.ID, err)
		}
	}

	if got := st.ListRiders(store.RiderFilter{}); len(got) != 3 {
		t.Errorf("%d rider(s) altogether, want 3", len(got))
	}
	if got := st.ListRiders(store.RiderFilter{OnDuty: true}); len(got) != 2 {
		t.Errorf("%d rider(s) on duty, want 2", len(got))
	}
	if got := st.ListRiders(store.RiderFilter{OnDuty: true, HasRoom: true}); len(got) != 1 {
		t.Errorf("%d rider(s) on duty with room, want 1", len(got))
	}
	if got := st.ListRiders(store.RiderFilter{ZoneID: "Z-02"}); len(got) != 1 {
		t.Errorf("%d rider(s) in Z-02, want 1", len(got))
	}
	if _, err := st.Rider("R-09"); err == nil {
		t.Error("a rider that is not on the books was handed over")
	}
	if err := st.PutRider(model.Rider{}); err == nil {
		t.Error("a rider with no identifier was accepted")
	}
}

func TestOrderFilters(t *testing.T) {
	st := fresh()
	for _, order := range []model.Order{
		{ID: "O-0001", ShopID: "S-001", ZoneID: "Z-01", RiderID: "R-01", State: model.OrderDelivered},
		{ID: "O-0002", ShopID: "S-001", ZoneID: "Z-02", State: model.OrderWaiting},
		{ID: "O-0003", ShopID: "S-002", ZoneID: "Z-01", RiderID: "R-01", State: model.OrderAssigned},
	} {
		if err := st.PutOrder(order); err != nil {
			t.Fatalf("put %s: %v", order.ID, err)
		}
	}

	if got := st.ListOrders(store.OrderFilter{}); len(got) != 3 {
		t.Errorf("%d order(s) altogether, want 3", len(got))
	}
	if got := st.ListOrders(store.OrderFilter{Open: true}); len(got) != 2 {
		t.Errorf("%d open order(s), want 2", len(got))
	}
	if got := st.ListOrders(store.OrderFilter{Waiting: true}); len(got) != 1 {
		t.Errorf("%d waiting order(s), want 1", len(got))
	}
	if got := st.ListOrders(store.OrderFilter{RiderID: "R-01"}); len(got) != 2 {
		t.Errorf("%d order(s) with R-01, want 2", len(got))
	}
	if got := st.ListOrders(store.OrderFilter{ShopID: "S-001"}); len(got) != 2 {
		t.Errorf("%d order(s) from S-001, want 2", len(got))
	}
	if got := st.ListOrders(store.OrderFilter{ZoneID: "Z-01"}); len(got) != 2 {
		t.Errorf("%d order(s) going to Z-01, want 2", len(got))
	}
	if _, err := st.Order("O-9999"); err == nil {
		t.Error("an order that is not on the books was handed over")
	}
	if err := st.PutOrder(model.Order{}); err == nil {
		t.Error("an order with no identifier was accepted")
	}
}

func TestOrdersComeBackInIdentifierOrder(t *testing.T) {
	st := fresh()
	for _, id := range []string{"O-0003", "O-0001", "O-0002"} {
		if err := st.PutOrder(model.Order{ID: id, State: model.OrderWaiting}); err != nil {
			t.Fatalf("put %s: %v", id, err)
		}
	}
	got := st.ListOrders(store.OrderFilter{})
	for i, want := range []string{"O-0001", "O-0002", "O-0003"} {
		if got[i].ID != want {
			t.Errorf("order %d is %s, want %s", i+1, got[i].ID, want)
		}
	}
}

func TestRoutesAreCopiedBothWays(t *testing.T) {
	st := fresh()
	stops := []model.Stop{
		{OrderID: "O-0001", Kind: model.StopPickUp, ZoneID: "Z-01", DueAt: model.At(2026, 8, 16, 12, 0)},
		{OrderID: "O-0001", Kind: model.StopDrop, ZoneID: "Z-01", DueAt: model.At(2026, 8, 16, 12, 30)},
	}
	if err := st.PutRoute("R-01", stops); err != nil {
		t.Fatalf("put a route: %v", err)
	}

	// Changing the caller's slice afterwards must not reach the books.
	stops[0].OrderID = "O-9999"
	held := st.Route("R-01")
	if held[0].OrderID != "O-0001" {
		t.Errorf("the route on the books changed to %s when the caller's slice did", held[0].OrderID)
	}

	// And changing what came out must not reach them either.
	held[1].OrderID = "O-8888"
	again := st.Route("R-01")
	if again[1].OrderID != "O-0001" {
		t.Errorf("the route on the books changed to %s when the copy did", again[1].OrderID)
	}

	if got := st.Route("R-09"); len(got) != 0 {
		t.Errorf("a rider with no route gave %d stop(s)", len(got))
	}
	if err := st.PutRoute("", nil); err == nil {
		t.Error("a route with no rider was accepted")
	}
}

func TestRoutesHandsBackEveryRider(t *testing.T) {
	st := fresh()
	for _, riderID := range []string{"R-01", "R-02"} {
		if err := st.PutRoute(riderID, []model.Stop{
			{OrderID: "O-0001", Kind: model.StopPickUp, DueAt: model.At(2026, 8, 16, 12, 0)},
		}); err != nil {
			t.Fatalf("put a route for %s: %v", riderID, err)
		}
	}

	routes := st.Routes()
	if len(routes) != 2 {
		t.Errorf("%d route(s), want 2", len(routes))
	}
	routes["R-01"][0].OrderID = "O-9999"
	if st.Route("R-01")[0].OrderID != "O-0001" {
		t.Error("changing the map that came out reached the books")
	}
}
