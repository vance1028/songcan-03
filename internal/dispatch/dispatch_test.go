package dispatch_test

import (
	"errors"
	"strings"
	"testing"

	"songcan/internal/dispatch"
	"songcan/internal/errs"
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

func TestPlaceAnOrder(t *testing.T) {
	st := loaded(t)
	service := dispatch.New(st)

	got, err := service.Place(dispatch.Order{
		ShopID: "S-001", ZoneID: "Z-02", FoodFen: 3000, FeeFen: 400, Operator: "客服甲",
	})
	if err != nil {
		t.Fatalf("place an order: %v", err)
	}
	if got.ID != "O-0019" {
		t.Errorf("the new order is %s, want O-0019", got.ID)
	}
	if got.State != model.OrderWaiting {
		t.Errorf("the new order is %s, want waiting", got.State)
	}
	if want := got.PlacedAt.Add(model.PromiseMinutes * 60 * 1e9); !got.PromisedAt.Equal(want) {
		t.Errorf("the order is promised at %s, want %s",
			model.Stamp(got.PromisedAt), model.Stamp(want))
	}

	shop, err := st.Shop("S-001")
	if err != nil {
		t.Fatalf("read the shop: %v", err)
	}
	if shop.Orders != 3 {
		t.Errorf("S-001 has taken %d order(s), want 3", shop.Orders)
	}
}

func TestPlaceRefusals(t *testing.T) {
	service := dispatch.New(loaded(t))

	for _, c := range []struct {
		name string
		ask  dispatch.Order
		code errs.Code
	}{
		{"no food", dispatch.Order{ShopID: "S-001", ZoneID: "Z-01", FoodFen: 0}, errs.CodeBadRequest},
		{"a negative fee", dispatch.Order{ShopID: "S-001", ZoneID: "Z-01", FoodFen: 100, FeeFen: -1}, errs.CodeBadRequest},
		{"no such shop", dispatch.Order{ShopID: "S-999", ZoneID: "Z-01", FoodFen: 100}, errs.CodeShopNotFound},
		{"a closed shop", dispatch.Order{ShopID: "S-007", ZoneID: "Z-05", FoodFen: 100}, errs.CodeShopClosed},
		{"no such zone", dispatch.Order{ShopID: "S-001", ZoneID: "Z-99", FoodFen: 100}, errs.CodeZoneNotFound},
		{"too far", dispatch.Order{ShopID: "S-001", ZoneID: "Z-05", FoodFen: 100}, errs.CodeOutOfRange},
	} {
		_, err := service.Place(c.ask)
		if err == nil {
			t.Errorf("%s was accepted", c.name)
			continue
		}
		if got := errs.CodeOf(err); got != c.code {
			t.Errorf("%s was refused with %q, want %q", c.name, got, c.code)
		}
	}
}

func TestWaitingQueue(t *testing.T) {
	entries := dispatch.New(loaded(t)).Waiting()
	if len(entries) != 6 {
		t.Fatalf("%d order(s) waiting, want 6", len(entries))
	}
	if entries[0].OrderID != "O-0013" {
		t.Errorf("the head of the queue is %s, want O-0013", entries[0].OrderID)
	}
}

func TestAssignTheHeadOfTheQueue(t *testing.T) {
	st := loaded(t)
	service := dispatch.New(st)

	got, err := service.Assign("O-0013", "调度员甲")
	if err != nil {
		t.Fatalf("hand out O-0013: %v", err)
	}
	if got.RiderID != "R-04" {
		t.Errorf("O-0013 went to %s, want R-04: the nearest rider with room", got.RiderID)
	}
	if got.Stops != 2 {
		t.Errorf("R-04's route holds %d stop(s), want 2", got.Stops)
	}
	if want := "11:30"; model.Clock(got.PickUpAt) != want {
		t.Errorf("the food is collected at %s, want %s", model.Clock(got.PickUpAt), want)
	}
	if want := "12:00"; model.Clock(got.DropAt) != want {
		t.Errorf("the food is handed over at %s, want %s", model.Clock(got.DropAt), want)
	}

	order, err := st.Order("O-0013")
	if err != nil {
		t.Fatalf("read O-0013: %v", err)
	}
	if order.State != model.OrderAssigned || order.RiderID != "R-04" {
		t.Errorf("O-0013 is %s with %s, want assigned with R-04", order.State, order.RiderID)
	}
	rider, err := st.Rider("R-04")
	if err != nil {
		t.Fatalf("read R-04: %v", err)
	}
	if rider.Load != 1 || rider.State != model.RiderRiding {
		t.Errorf("R-04 is carrying %d and is %s, want 1 and riding", rider.Load, rider.State)
	}
}

func TestAssignIntoABusyRidersRoute(t *testing.T) {
	st := loaded(t)
	got, err := dispatch.New(st).Assign("O-0009", "调度员甲")
	if err != nil {
		t.Fatalf("hand out O-0009: %v", err)
	}
	if got.RiderID != "R-01" {
		t.Errorf("O-0009 went to %s, want R-01", got.RiderID)
	}
	if got.Stops != 4 {
		t.Errorf("R-01's route holds %d stop(s), want 4", got.Stops)
	}
	want := []string{
		"O-0009 取餐@Z-01", "O-0009 送达@Z-01",
		"O-0006 取餐@Z-02", "O-0006 送达@Z-02",
	}
	if strings.Join(got.Route, " | ") != strings.Join(want, " | ") {
		t.Errorf("R-01's route came out\n  %s\nwant\n  %s",
			strings.Join(got.Route, " | "), strings.Join(want, " | "))
	}
}

func TestAssignRefusals(t *testing.T) {
	st := loaded(t)
	service := dispatch.New(st)

	if _, err := service.Assign("O-0013", ""); err == nil {
		t.Error("handing out with nobody handing it was accepted")
	} else if got := errs.CodeOf(err); got != errs.CodeNoOperator {
		t.Errorf("no operator was refused with %q", got)
	}
	if _, err := service.Assign("O-9999", "调度员甲"); err == nil {
		t.Error("handing out an order that is not on the books was accepted")
	}
	if _, err := service.Assign("O-0001", "调度员甲"); err == nil {
		t.Error("handing out an order that already landed was accepted")
	} else if got := errs.CodeOf(err); got != errs.CodeAlreadyPlaced {
		t.Errorf("a delivered order was refused with %q", got)
	}
}

func TestAssignWhenNoRiderHasRoom(t *testing.T) {
	st := loaded(t)
	for _, riderID := range []string{"R-01", "R-02", "R-04"} {
		rider, err := st.Rider(riderID)
		if err != nil {
			t.Fatalf("read %s: %v", riderID, err)
		}
		rider.State = model.RiderOff
		if err := st.PutRider(rider); err != nil {
			t.Fatalf("put %s: %v", riderID, err)
		}
	}

	_, err := dispatch.New(st).Assign("O-0013", "调度员甲")
	if err == nil {
		t.Fatal("an order was handed out with no rider free")
	}
	if !errors.Is(err, errs.NoRider) {
		t.Errorf("no free rider was refused with %v", err)
	}
	if !errs.WorthAnotherGo(err) {
		t.Error("no free rider is not worth another go")
	}
}

func TestSweepHandsOutTheQueueInOrder(t *testing.T) {
	st := loaded(t)
	round, err := dispatch.New(st).Sweep("调度员甲", 3)
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}

	if round.Asked != 6 {
		t.Errorf("the round looked at %d order(s), want 6", round.Asked)
	}
	if round.Handed != 3 {
		t.Errorf("the round handed out %d order(s), want 3", round.Handed)
	}
	if round.Left != 3 {
		t.Errorf("%d order(s) are still waiting, want 3", round.Left)
	}
	want := []string{"O-0013", "O-0009", "O-0010"}
	for i, id := range want {
		if round.Assignments[i].OrderID != id {
			t.Errorf("handing out %d was %s, want %s", i+1, round.Assignments[i].OrderID, id)
		}
	}
}

func TestSweepRefusals(t *testing.T) {
	service := dispatch.New(loaded(t))
	if _, err := service.Sweep("", 3); err == nil {
		t.Error("a sweep with nobody handing them out was accepted")
	}
	if _, err := service.Sweep("调度员甲", 0); err == nil {
		t.Error("a sweep of no orders was accepted")
	}
}

func TestPickUpAndDeliver(t *testing.T) {
	st := loaded(t)
	service := dispatch.New(st)

	if _, err := service.PickUp("O-0007"); err != nil {
		t.Fatalf("collect O-0007: %v", err)
	}
	order, err := st.Order("O-0007")
	if err != nil {
		t.Fatalf("read O-0007: %v", err)
	}
	if order.State != model.OrderPickedUp {
		t.Errorf("O-0007 is %s, want picked up", order.State)
	}
	if _, err := service.PickUp("O-0007"); err == nil {
		t.Error("collecting the same order twice was accepted")
	}

	if _, err := service.Deliver("O-0007"); err != nil {
		t.Fatalf("hand O-0007 over: %v", err)
	}
	order, err = st.Order("O-0007")
	if err != nil {
		t.Fatalf("read O-0007: %v", err)
	}
	if order.State != model.OrderDelivered || order.DeliveredAt.IsZero() {
		t.Errorf("O-0007 is %s at %s, want delivered with a time",
			order.State, model.Stamp(order.DeliveredAt))
	}

	rider, err := st.Rider("R-03")
	if err != nil {
		t.Fatalf("read R-03: %v", err)
	}
	if rider.Load != 1 || rider.Delivered != 12 {
		t.Errorf("R-03 is carrying %d and has delivered %d, want 1 and 12",
			rider.Load, rider.Delivered)
	}
	if got := len(st.Route("R-03")); got != 2 {
		t.Errorf("R-03's route holds %d stop(s), want 2", got)
	}
	if _, err := service.Deliver("O-0007"); err == nil {
		t.Error("handing the same order over twice was accepted")
	}
}

func TestCancel(t *testing.T) {
	st := loaded(t)
	service := dispatch.New(st)

	got, err := service.Cancel("O-0008", errs.CodeShopClosed)
	if err != nil {
		t.Fatalf("take O-0008 off the board: %v", err)
	}
	if got.State != model.OrderCancelled || got.Code != string(errs.CodeShopClosed) {
		t.Errorf("O-0008 is %s with %q, want cancelled with SHOP_CLOSED", got.State, got.Code)
	}
	rider, err := st.Rider("R-03")
	if err != nil {
		t.Fatalf("read R-03: %v", err)
	}
	if rider.Load != 1 {
		t.Errorf("R-03 is carrying %d, want 1", rider.Load)
	}
	if got := len(st.Route("R-03")); got != 2 {
		t.Errorf("R-03's route holds %d stop(s), want 2", got)
	}

	if _, err := service.Cancel("O-0008", errs.CodeShopClosed); err == nil {
		t.Error("cancelling the same order twice was accepted")
	}
	if _, err := service.Cancel("O-0011", ""); err == nil {
		t.Error("cancelling with no reason was accepted")
	}
	if _, err := service.Cancel("O-0011", errs.Code("NONSENSE")); err == nil {
		t.Error("cancelling with a reason the board does not know was accepted")
	}
}

func TestRouteOf(t *testing.T) {
	service := dispatch.New(loaded(t))

	held, err := service.RouteOf("R-03")
	if err != nil {
		t.Fatalf("read R-03's route: %v", err)
	}
	if held.Len() != 4 {
		t.Errorf("R-03's route holds %d stop(s), want 4", held.Len())
	}
	if !held.InDueOrder() {
		t.Error("R-03's route is not in due order")
	}
	if held.Duplicates() != 0 {
		t.Errorf("R-03's route holds %d duplicated stop(s)", held.Duplicates())
	}
	if !held.PickUpBeforeDrop() {
		t.Error("R-03 drops an order before picking it up")
	}

	if _, err := service.RouteOf("R-09"); err == nil {
		t.Error("the route of a rider who is not on the books was handed over")
	}
}
