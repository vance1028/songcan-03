package model_test

import (
	"testing"
	"time"

	"songcan/internal/model"
)

func TestStampAndClock(t *testing.T) {
	at := model.At(2026, 8, 16, 12, 30)
	if got := model.Stamp(at); got != "2026-08-16 12:30" {
		t.Errorf("the instant prints as %q", got)
	}
	if got := model.Clock(at); got != "12:30" {
		t.Errorf("the time of day prints as %q", got)
	}
}

func TestParseStamp(t *testing.T) {
	got, err := model.ParseStamp("2026-08-16T12:30:00+08:00")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !got.Equal(model.At(2026, 8, 16, 12, 30)) {
		t.Errorf("%s does not stand for the same instant as the built one", got.Format(time.RFC3339))
	}
	for _, text := range []string{"", "nonsense", "2026-08-16 12:30", "2026-13-40T00:00:00Z"} {
		if _, err := model.ParseStamp(text); err == nil {
			t.Errorf("%q was accepted", text)
		}
	}
}

func TestZoneMetres(t *testing.T) {
	near := model.Zone{ID: "Z-01", Index: 1}
	far := model.Zone{ID: "Z-05", Index: 8}

	if got := near.MetresTo(near); got != 0 {
		t.Errorf("a zone is %d m from itself", got)
	}
	if got := near.MetresTo(far); got != 7*model.StepMetres {
		t.Errorf("Z-01 is %d m from Z-05, want %d", got, 7*model.StepMetres)
	}
	if got := far.MetresTo(near); got != near.MetresTo(far) {
		t.Errorf("the distance is not the same both ways: %d and %d", got, near.MetresTo(far))
	}
}

func TestShopTaking(t *testing.T) {
	for state, want := range map[model.ShopState]bool{
		model.ShopOpen:    true,
		model.ShopBusy:    true,
		model.ShopClosed2: false,
	} {
		if got := (model.Shop{State: state}).Taking(); got != want {
			t.Errorf("a %s shop taking = %v, want %v", state, got, want)
		}
	}
	if got := model.ShopStateLabel(model.ShopBusy); got != "出餐慢" {
		t.Errorf("a busy shop prints as %q", got)
	}
	if got := model.ShopStateLabel(model.ShopState("nonsense")); got != "未知" {
		t.Errorf("an unknown shop state prints as %q", got)
	}
}

func TestRiderRoomAndDuty(t *testing.T) {
	for _, c := range []struct {
		rider model.Rider
		room  int
		duty  bool
	}{
		{model.Rider{State: model.RiderIdle, Load: 0, Cap: 4}, 4, true},
		{model.Rider{State: model.RiderRiding, Load: 2, Cap: 5}, 3, true},
		{model.Rider{State: model.RiderRiding, Load: 2, Cap: 2}, 0, true},
		{model.Rider{State: model.RiderRiding, Load: 3, Cap: 2}, 0, true},
		{model.Rider{State: model.RiderResting, Load: 0, Cap: 3}, 3, false},
		{model.Rider{State: model.RiderOff, Load: 0, Cap: 5}, 5, false},
		// The board's own limit wins over a generous cap.
		{model.Rider{State: model.RiderIdle, Load: 0, Cap: 99}, model.MaxLoad, true},
	} {
		if got := c.rider.Room(); got != c.room {
			t.Errorf("a %s rider carrying %d of %d has room for %d, want %d",
				c.rider.State, c.rider.Load, c.rider.Cap, got, c.room)
		}
		if got := c.rider.OnDuty(); got != c.duty {
			t.Errorf("a %s rider on duty = %v, want %v", c.rider.State, got, c.duty)
		}
	}
	if got := model.RiderStateLabel(model.RiderOff); got != "已下线" {
		t.Errorf("an off rider prints as %q", got)
	}
}

func TestOrderOpenAndLate(t *testing.T) {
	now := model.At(2026, 8, 16, 12, 30)

	for state, want := range map[model.OrderState]bool{
		model.OrderWaiting:   true,
		model.OrderAssigned:  true,
		model.OrderPickedUp:  true,
		model.OrderDelivered: false,
		model.OrderCancelled: false,
	} {
		if got := (model.Order{State: state}).Open(); got != want {
			t.Errorf("a %s order open = %v, want %v", state, got, want)
		}
	}

	waitingLate := model.Order{State: model.OrderWaiting, PromisedAt: model.At(2026, 8, 16, 12, 15)}
	if !waitingLate.Late(now) {
		t.Error("an order promised at 12:15 is not late at 12:30")
	}
	waitingFine := model.Order{State: model.OrderWaiting, PromisedAt: model.At(2026, 8, 16, 12, 45)}
	if waitingFine.Late(now) {
		t.Error("an order promised at 12:45 is late at 12:30")
	}

	deliveredLate := model.Order{
		State:       model.OrderDelivered,
		PromisedAt:  model.At(2026, 8, 16, 12, 5),
		DeliveredAt: model.At(2026, 8, 16, 12, 14),
	}
	if !deliveredLate.Late(now) {
		t.Error("an order that landed after its promise is not late")
	}
	deliveredFine := model.Order{
		State:       model.OrderDelivered,
		PromisedAt:  model.At(2026, 8, 16, 12, 5),
		DeliveredAt: model.At(2026, 8, 16, 11, 59),
	}
	if deliveredFine.Late(now) {
		t.Error("an order that landed on time is late")
	}
	cancelled := model.Order{State: model.OrderCancelled, PromisedAt: model.At(2026, 8, 16, 11, 0)}
	if cancelled.Late(now) {
		t.Error("a cancelled order is late")
	}
}

func TestOrderTier(t *testing.T) {
	now := model.At(2026, 8, 16, 12, 30)

	late := model.Order{State: model.OrderWaiting, PromisedAt: model.At(2026, 8, 16, 12, 15)}
	if got := late.TierAt(now); got != model.TierLate {
		t.Errorf("a late order is tier %d, want %d", got, model.TierLate)
	}
	promised := model.Order{State: model.OrderWaiting, PromisedAt: model.At(2026, 8, 16, 12, 45)}
	if got := promised.TierAt(now); got != model.TierPromised {
		t.Errorf("an order inside its promise is tier %d, want %d", got, model.TierPromised)
	}
	// Asked for later beats being late: the customer does not want it yet.
	asked := model.Order{
		State: model.OrderWaiting, Asked: true,
		PromisedAt: model.At(2026, 8, 16, 12, 15),
	}
	if got := asked.TierAt(now); got != model.TierEasy {
		t.Errorf("an order asked for later is tier %d, want %d", got, model.TierEasy)
	}

	if got := model.TierLabel(model.TierLate); got != "已超时" {
		t.Errorf("the late tier prints as %q", got)
	}
	if got := model.TierLabel(model.Tier(9)); got != "未知" {
		t.Errorf("an unknown tier prints as %q", got)
	}
}

func TestYuan(t *testing.T) {
	for fen, want := range map[int]string{
		0: "0.00", 5: "0.05", 50: "0.50", 100: "1.00",
		1234: "12.34", 67100: "671.00", -200: "-2.00",
	} {
		if got := model.Yuan(fen); got != want {
			t.Errorf("%d fen prints as %q, want %q", fen, got, want)
		}
	}
}

func TestOrderTotal(t *testing.T) {
	order := model.Order{FoodFen: 4200, FeeFen: 500}
	if got := order.TotalFen(); got != 4700 {
		t.Errorf("the order comes to %d fen, want 4700", got)
	}
}

func TestStopLabel(t *testing.T) {
	stop := model.Stop{OrderID: "O-0009", Kind: model.StopPickUp, ZoneID: "Z-01"}
	if got := stop.Label(); got != "O-0009 取餐@Z-01" {
		t.Errorf("the stop prints as %q", got)
	}
	if got := model.StopKindLabel(model.StopDrop); got != "送达" {
		t.Errorf("a drop prints as %q", got)
	}
	if got := model.StopKindLabel(model.StopKind("nonsense")); got != "未知" {
		t.Errorf("an unknown stop kind prints as %q", got)
	}
}
