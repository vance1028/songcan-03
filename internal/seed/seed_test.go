package seed_test

import (
	"testing"

	"songcan/internal/model"
	"songcan/internal/seed"
	"songcan/internal/store"
)

func loaded(t *testing.T) *store.Store {
	t.Helper()
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration board: %v", err)
	}
	return st
}

func TestLoadPinsTheBooksToLunchtime(t *testing.T) {
	st := loaded(t)
	if got := model.Stamp(st.Now()); got != "2026-08-16 12:30" {
		t.Errorf("the books are kept at %q, want 2026-08-16 12:30", got)
	}
	year, month, day, hour, minute := seed.At()
	if year != 2026 || month != 8 || day != 16 || hour != 12 || minute != 30 {
		t.Errorf("the board says it is at %d-%02d-%02d %02d:%02d", year, month, day, hour, minute)
	}
}

func TestLoadCountsUp(t *testing.T) {
	st := loaded(t)

	if got := len(st.ListZones()); got != 5 {
		t.Errorf("%d zone(s), want 5", got)
	}
	if got := len(st.ListShops(store.ShopFilter{})); got != 9 {
		t.Errorf("%d shop(s), want 9", got)
	}
	if got := len(st.ListRiders(store.RiderFilter{})); got != 6 {
		t.Errorf("%d rider(s), want 6", got)
	}
	if got := len(st.ListOrders(store.OrderFilter{})); got != seed.Orders {
		t.Errorf("%d order(s), want %d", got, seed.Orders)
	}
}

func TestLoadCarriesOnFromTheOrdersItHolds(t *testing.T) {
	st := loaded(t)
	if got := st.NextOrderID(); got != "O-0019" {
		t.Errorf("the next order identifier is %q, want O-0019", got)
	}
	if _, err := st.Order("O-0019"); err == nil {
		t.Error("O-0019 was already on the books")
	}
}

func TestLoadHasAShopWithNoPrepTime(t *testing.T) {
	// S-009 was entered in a hurry, which is what makes settling O-0005
	// impossible without a guard.
	shop, err := loaded(t).Shop("S-009")
	if err != nil {
		t.Fatalf("read S-009: %v", err)
	}
	if shop.PrepMinutes != 0 {
		t.Errorf("S-009 takes %d minute(s) to cook, want 0", shop.PrepMinutes)
	}
	if !shop.Taking() {
		t.Error("S-009 is not taking orders")
	}
}

func TestLoadHasTwoOrdersAskedForLater(t *testing.T) {
	// Both were placed before every late order, which is what a queue has to keep
	// in the right tier whatever the clock says.
	st := loaded(t)
	for _, id := range []string{"O-0012", "O-0014"} {
		order, err := st.Order(id)
		if err != nil {
			t.Fatalf("read %s: %v", id, err)
		}
		if !order.Asked {
			t.Errorf("%s was not asked for later", id)
		}
		if order.State != model.OrderWaiting {
			t.Errorf("%s is %s, want waiting", id, order.State)
		}
	}

	asked, err := st.Order("O-0014")
	if err != nil {
		t.Fatalf("read O-0014: %v", err)
	}
	late, err := st.Order("O-0013")
	if err != nil {
		t.Fatalf("read O-0013: %v", err)
	}
	if !asked.PlacedAt.Before(late.PlacedAt) {
		t.Errorf("O-0014 was placed at %s and O-0013 at %s: the asked one has to come first on the clock",
			model.Stamp(asked.PlacedAt), model.Stamp(late.PlacedAt))
	}
}

func TestLoadStates(t *testing.T) {
	st := loaded(t)
	for state, want := range map[model.OrderState]int{
		model.OrderWaiting:   6,
		model.OrderAssigned:  2,
		model.OrderPickedUp:  1,
		model.OrderDelivered: 5,
		model.OrderCancelled: 4,
	} {
		if got := len(st.ListOrders(store.OrderFilter{State: state})); got != want {
			t.Errorf("%d order(s) are %s, want %d", got, state, want)
		}
	}
}

func TestLoadRoutes(t *testing.T) {
	st := loaded(t)
	routes := st.Routes()
	if len(routes) != 2 {
		t.Errorf("%d rider(s) have a route, want 2", len(routes))
	}
	if got := len(st.Route("R-01")); got != 2 {
		t.Errorf("R-01's route holds %d stop(s), want 2", got)
	}
	if got := len(st.Route("R-03")); got != 4 {
		t.Errorf("R-03's route holds %d stop(s), want 4", got)
	}
	if got := len(st.Route("R-04")); got != 0 {
		t.Errorf("R-04's route holds %d stop(s), want none", got)
	}
}

func TestLoadRiders(t *testing.T) {
	st := loaded(t)
	if got := len(st.ListRiders(store.RiderFilter{OnDuty: true})); got != 4 {
		t.Errorf("%d rider(s) on duty, want 4", got)
	}
	if got := len(st.ListRiders(store.RiderFilter{OnDuty: true, HasRoom: true})); got != 3 {
		t.Errorf("%d rider(s) on duty with room, want 3", got)
	}

	full, err := st.Rider("R-03")
	if err != nil {
		t.Fatalf("read R-03: %v", err)
	}
	if full.Room() != 0 {
		t.Errorf("R-03 has room for %d, want none", full.Room())
	}
}

func TestLoadCancelledCodes(t *testing.T) {
	st := loaded(t)
	counts := map[string]int{}
	for _, order := range st.ListOrders(store.OrderFilter{State: model.OrderCancelled}) {
		if order.Code == "" {
			t.Errorf("%s was cancelled with no reason", order.ID)
		}
		counts[order.Code]++
	}
	if counts["SHOP_CLOSED"] != 2 {
		t.Errorf("%d order(s) were cancelled because a shop was closed, want 2", counts["SHOP_CLOSED"])
	}
	if counts["OUT_OF_RANGE"] != 1 || counts["RIDER_OFFLINE"] != 1 {
		t.Errorf("the other reasons came out %d and %d, want 1 and 1",
			counts["OUT_OF_RANGE"], counts["RIDER_OFFLINE"])
	}
}

func TestLoadIsFreshEveryTime(t *testing.T) {
	first := loaded(t)
	first.SetNow(model.At(2026, 8, 16, 23, 0))
	second := loaded(t)
	if got := model.Stamp(second.Now()); got != "2026-08-16 12:30" {
		t.Errorf("a freshly loaded board is kept at %q", got)
	}
}
