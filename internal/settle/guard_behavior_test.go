package settle_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"songcan/internal/errs"
	"songcan/internal/model"
	"songcan/internal/seed"
	"songcan/internal/settle"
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

// TestSettleGuardTurnsABadOrderIntoARefusal is the plain statement of what the
// guard is for: the run comes back, and the order that could not be worked out
// comes back as a refusal rather than taking the process with it.
func TestSettleGuardTurnsABadOrderIntoARefusal(t *testing.T) {
	run, err := settle.New(loaded(t)).Day("结算员甲")
	if err != nil {
		t.Fatalf("settle the day: %v", err)
	}

	if run.Orders != 5 {
		t.Errorf("the run looked at %d order(s), want 5", run.Orders)
	}
	if run.Settled != 4 {
		t.Errorf("the run settled %d order(s), want 4", run.Settled)
	}
	if len(run.Refused) != 1 {
		t.Fatalf("the run refused %d order(s), want 1: O-0005 comes from a shop with no prep time",
			len(run.Refused))
	}
	if got := run.Refused[0].OrderID; got != "O-0005" {
		t.Errorf("the refused order is %s, want O-0005", got)
	}
	if got := run.Refused[0].Code; got != string(errs.CodeBadRequest) {
		t.Errorf("O-0005 was refused with %q, want %q", got, errs.CodeBadRequest)
	}
	if detail := run.Refused[0].Detail; !strings.Contains(detail, "divide by zero") {
		t.Errorf("the refusal says %q, want it to carry what went wrong", detail)
	}
}

func TestSettleGuardOfEveryUnworkableShop(t *testing.T) {
	// Several delivered orders whose shops were entered without a prep time. Each
	// one has to come back as a refusal, and the ones that are fine still settle.
	st := store.New(model.At(2026, 8, 16, 12, 30))
	if err := st.PutZone(model.Zone{ID: "Z-01", Name: "学府路", Index: 1}); err != nil {
		t.Fatalf("put a zone: %v", err)
	}
	if err := st.PutRider(model.Rider{
		ID: "R-01", Name: "赵晓", ZoneID: "Z-01", State: model.RiderIdle, Cap: 5,
	}); err != nil {
		t.Fatalf("put a rider: %v", err)
	}

	for i := 0; i < 10; i++ {
		prep := 0
		if i%2 == 0 {
			prep = 10
		}
		shopID := fmt.Sprintf("S-%03d", i+1)
		if err := st.PutShop(model.Shop{
			ID: shopID, Name: "店", ZoneID: "Z-01", State: model.ShopOpen, PrepMinutes: prep,
		}); err != nil {
			t.Fatalf("put %s: %v", shopID, err)
		}
		if err := st.PutOrder(model.Order{
			ID: fmt.Sprintf("O-%04d", i+1), ShopID: shopID, ZoneID: "Z-01", RiderID: "R-01",
			PlacedAt:    model.At(2026, 8, 16, 11, 0),
			PromisedAt:  model.At(2026, 8, 16, 11, 45),
			DeliveredAt: model.At(2026, 8, 16, 11, 30),
			FoodFen:     2000, FeeFen: 500, State: model.OrderDelivered,
		}); err != nil {
			t.Fatalf("put an order for %s: %v", shopID, err)
		}
	}

	run, err := settle.New(st).Day("结算员甲")
	if err != nil {
		t.Fatalf("settle the day: %v", err)
	}
	if run.Orders != 10 {
		t.Errorf("the run looked at %d order(s), want 10", run.Orders)
	}
	if run.Settled != 5 {
		t.Errorf("the run settled %d order(s), want 5", run.Settled)
	}
	if len(run.Refused) != 5 {
		t.Fatalf("the run refused %d order(s), want 5", len(run.Refused))
	}
	for _, refusal := range run.Refused {
		if refusal.Code != string(errs.CodeBadRequest) {
			t.Errorf("%s was refused with %q, want %q",
				refusal.OrderID, refusal.Code, errs.CodeBadRequest)
		}
	}
}

func TestSettleGuardOfABoardWhereNothingCanBeSettled(t *testing.T) {
	// Every shop on the board was entered without a prep time, so every single
	// order goes through the guard. The run still has to come back.
	st := store.New(model.At(2026, 8, 16, 12, 30))
	if err := st.PutZone(model.Zone{ID: "Z-01", Name: "学府路", Index: 1}); err != nil {
		t.Fatalf("put a zone: %v", err)
	}
	if err := st.PutShop(model.Shop{
		ID: "S-001", Name: "临时档口", ZoneID: "Z-01", State: model.ShopOpen, PrepMinutes: 0,
	}); err != nil {
		t.Fatalf("put a shop: %v", err)
	}
	for i := 0; i < 6; i++ {
		if err := st.PutOrder(model.Order{
			ID: fmt.Sprintf("O-%04d", i+1), ShopID: "S-001", ZoneID: "Z-01",
			PlacedAt:    model.At(2026, 8, 16, 11, 0),
			PromisedAt:  model.At(2026, 8, 16, 11, 45),
			DeliveredAt: model.At(2026, 8, 16, 11, 30),
			FoodFen:     2000, FeeFen: 500, State: model.OrderDelivered,
		}); err != nil {
			t.Fatalf("put an order: %v", err)
		}
	}

	run, err := settle.New(st).Day("结算员甲")
	if err != nil {
		t.Fatalf("settle the day: %v", err)
	}
	if run.Settled != 0 {
		t.Errorf("the run settled %d order(s), want none", run.Settled)
	}
	if len(run.Refused) != 6 {
		t.Errorf("the run refused %d order(s), want 6", len(run.Refused))
	}
	if run.FeeFen != 0 || run.PayFen != 0 || run.KeepFen != 0 {
		t.Errorf("nothing settled but the run carries fee %d / keep %d / pay %d",
			run.FeeFen, run.KeepFen, run.PayFen)
	}
}

func TestSettleGuardLetsTheRunCarryOnAfterwards(t *testing.T) {
	// The order that cannot be worked out sits in the middle of the run, and the
	// ones after it still have to settle.
	st := loaded(t)
	run, err := settle.New(st).Day("结算员甲")
	if err != nil {
		t.Fatalf("settle the day: %v", err)
	}

	settled := map[string]bool{}
	for _, line := range run.Lines {
		settled[line.OrderID] = true
	}
	for _, id := range []string{"O-0001", "O-0002", "O-0003", "O-0004"} {
		if !settled[id] {
			t.Errorf("%s did not settle", id)
		}
	}
	if settled["O-0005"] {
		t.Error("O-0005 settled even though its shop has no prep time")
	}
}

func TestSettleGuardKeepsTheMoneyRight(t *testing.T) {
	run, err := settle.New(loaded(t)).Day("结算员甲")
	if err != nil {
		t.Fatalf("settle the day: %v", err)
	}

	for _, want := range []struct {
		orderID                          string
		feeFen, keepFen, payFen, fineFen int
		perMinuteFen                     int
		late                             bool
	}{
		{"O-0001", 500, 100, 700, 0, 41, false},
		{"O-0002", 300, 60, 340, 200, 37, true},
		{"O-0003", 400, 80, 620, 0, 26, false},
		{"O-0004", 600, 120, 580, 200, 60, true},
	} {
		var got settle.Line
		found := false
		for _, line := range run.Lines {
			if line.OrderID == want.orderID {
				got = line
				found = true
			}
		}
		if !found {
			t.Errorf("%s is missing from the run", want.orderID)
			continue
		}
		if got.FeeFen != want.feeFen || got.KeepFen != want.keepFen ||
			got.PayFen != want.payFen || got.FineFen != want.fineFen ||
			got.PerMinuteFen != want.perMinuteFen || got.Late != want.late {
			t.Errorf("%s settled as fee %d / keep %d / pay %d / fine %d / per minute %d / late %v, want %d / %d / %d / %d / %d / %v",
				want.orderID, got.FeeFen, got.KeepFen, got.PayFen, got.FineFen,
				got.PerMinuteFen, got.Late,
				want.feeFen, want.keepFen, want.payFen, want.fineFen,
				want.perMinuteFen, want.late)
		}
	}

	if run.FeeFen != 1800 || run.KeepFen != 360 || run.PayFen != 2240 || run.FineFen != 400 {
		t.Errorf("the run came to fee %d / keep %d / pay %d / fine %d, want 1800 / 360 / 2240 / 400",
			run.FeeFen, run.KeepFen, run.PayFen, run.FineFen)
	}
	if run.LateOrders != 2 {
		t.Errorf("%d order(s) landed late, want 2", run.LateOrders)
	}
	if !settle.Balances(run) {
		t.Error("the run's totals do not add up to its lines")
	}
}

func TestSettleGuardSheets(t *testing.T) {
	sheets, err := settle.New(loaded(t)).Sheets("结算员甲")
	if err != nil {
		t.Fatalf("work out the sheets: %v", err)
	}

	if len(sheets) != 2 {
		t.Fatalf("%d sheet(s) came out, want 2", len(sheets))
	}
	for _, want := range []struct {
		riderID            string
		orders             int
		payFen, fineFen    int
		lateOrders, metres int
	}{
		{"R-01", 2, 1040, 200, 1, 14400},
		{"R-03", 2, 1200, 200, 1, 18000},
	} {
		var got settle.Sheet
		for _, sheet := range sheets {
			if sheet.RiderID == want.riderID {
				got = sheet
			}
		}
		if got.Orders != want.orders || got.PayFen != want.payFen ||
			got.FineFen != want.fineFen || got.LateOrders != want.lateOrders ||
			got.Metres != want.metres {
			t.Errorf("%s came out orders %d / pay %d / fine %d / late %d / metres %d, want %d / %d / %d / %d / %d",
				want.riderID, got.Orders, got.PayFen, got.FineFen, got.LateOrders, got.Metres,
				want.orders, want.payFen, want.fineFen, want.lateOrders, want.metres)
		}
	}
}

func TestSettleGuardRunsAgainAndAgain(t *testing.T) {
	// Settling twice gives the same answer, and the guard does not leave anything
	// behind that makes the second run different.
	service := settle.New(loaded(t))
	first, err := service.Day("结算员甲")
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	for i := 0; i < 5; i++ {
		got, err := service.Day("结算员甲")
		if err != nil {
			t.Fatalf("run %d: %v", i+2, err)
		}
		if got.Settled != first.Settled || len(got.Refused) != len(first.Refused) ||
			got.PayFen != first.PayFen {
			t.Errorf("run %d gave settled %d / refused %d / pay %d, want %d / %d / %d",
				i+2, got.Settled, len(got.Refused), got.PayFen,
				first.Settled, len(first.Refused), first.PayFen)
		}
	}
}

func TestSettleGuardRefusalIsAnOrdinaryFailure(t *testing.T) {
	// The refusal the guard produces has to behave like every other failure on the
	// board: it carries a code, and errors.Is finds the sentinel.
	run, err := settle.New(loaded(t)).Day("结算员甲")
	if err != nil {
		t.Fatalf("settle the day: %v", err)
	}
	if len(run.Refused) == 0 {
		t.Fatal("nothing was refused, so there is no refusal to look at")
	}

	rebuilt := errs.New(errs.Code(run.Refused[0].Code), "%s", run.Refused[0].Detail)
	if !errors.Is(rebuilt, errs.BadRequest) {
		t.Error("the refusal does not read as a bad request")
	}
	if got := errs.CodeOf(rebuilt); got != errs.CodeBadRequest {
		t.Errorf("the refusal carries code %q, want %q", got, errs.CodeBadRequest)
	}
}

func TestSettleGuardRefusals(t *testing.T) {
	service := settle.New(loaded(t))
	if _, err := service.Day(""); err == nil {
		t.Error("a settlement run with nobody settling was accepted")
	}
	if _, err := service.Sheets(""); err == nil {
		t.Error("sheets with nobody settling were accepted")
	}
}

func TestSettleGuardPrintsALine(t *testing.T) {
	run, err := settle.New(loaded(t)).Day("结算员甲")
	if err != nil {
		t.Fatalf("settle the day: %v", err)
	}
	if len(run.Lines) == 0 {
		t.Fatal("nothing settled")
	}
	got := settle.Print(run.Lines[0])
	for _, want := range []string{"O-0001", "R-01", "5.00", "1.00", "7.00"} {
		if !strings.Contains(got, want) {
			t.Errorf("the printed line %q does not carry %q", got, want)
		}
	}
}
