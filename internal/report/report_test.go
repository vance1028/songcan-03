package report_test

import (
	"testing"

	"songcan/internal/report"
	"songcan/internal/seed"
	"songcan/internal/settle"
	"songcan/internal/sweep"
)

// loadedReport builds a report service over the demonstration board.
func loadedReport(t *testing.T) (*report.Service, error) {
	t.Helper()
	st, err := seed.Load()
	if err != nil {
		return nil, err
	}
	sweeps := sweep.New(st)
	settles := settle.New(st)
	return report.New(st, sweeps, settles), nil
}

func TestOverviewOfTheDemonstrationBoard(t *testing.T) {
	service, err := loadedReport(t)
	if err != nil {
		t.Fatalf("load the board: %v", err)
	}

	got, err := service.Overview()
	if err != nil {
		t.Fatalf("sum the board up: %v", err)
	}

	for _, want := range []struct {
		name string
		got  int
		want int
	}{
		{"zones", got.Zones, 5},
		{"shops", got.Shops, 9},
		{"shops taking", got.ShopsTaking, 8},
		{"riders", got.Riders, 6},
		{"riders on duty", got.RidersOnDuty, 4},
		{"room", got.Room, 13},
		{"orders", got.Orders, 18},
		{"waiting", got.Waiting, 6},
		{"riding", got.Riding, 3},
		{"delivered", got.Delivered, 5},
		{"cancelled", got.Cancelled, 4},
		{"late open", got.LateOpen, 3},
		{"late delivered", got.LateDelivered, 2},
		{"food fen", got.FoodFen, 67100},
		{"fee fen", got.FeeFen, 7500},
		{"short zones", got.ShortZones, 1},
	} {
		if want.got != want.want {
			t.Errorf("%s = %d, want %d", want.name, want.got, want.want)
		}
	}
	if got.At != "2026-08-16 12:30" {
		t.Errorf("the board is kept at %q, want 2026-08-16 12:30", got.At)
	}
}

func TestZonesReport(t *testing.T) {
	service, err := loadedReport(t)
	if err != nil {
		t.Fatalf("load the board: %v", err)
	}

	got := service.Zones()
	if len(got) != 5 {
		t.Fatalf("%d zone row(s), want 5", len(got))
	}
	if got[0].ZoneID != "Z-01" || got[4].ZoneID != "Z-05" {
		t.Errorf("the rows run %s..%s, want Z-01..Z-05", got[0].ZoneID, got[4].ZoneID)
	}
	if got[0].Shops != 3 || got[0].Riders != 1 || got[0].Orders != 3 || got[0].Waiting != 2 {
		t.Errorf("Z-01 = %d shop(s) / %d rider(s) / %d order(s) / %d waiting, want 3 / 1 / 3 / 2",
			got[0].Shops, got[0].Riders, got[0].Orders, got[0].Waiting)
	}
}

func TestShopsReport(t *testing.T) {
	service, err := loadedReport(t)
	if err != nil {
		t.Fatalf("load the board: %v", err)
	}

	got := service.Shops()
	if len(got) != 9 {
		t.Fatalf("%d shop row(s), want 9", len(got))
	}
	var spare *report.ShopRow
	for i := range got {
		if got[i].ShopID == "S-009" {
			spare = &got[i]
		}
	}
	if spare == nil {
		t.Fatal("S-009 is missing")
	}
	if spare.PrepMinutes != 0 {
		t.Errorf("S-009 takes %d minute(s) to cook, want 0: it was entered without one",
			spare.PrepMinutes)
	}
}

func TestRidersReport(t *testing.T) {
	service, err := loadedReport(t)
	if err != nil {
		t.Fatalf("load the board: %v", err)
	}

	got := service.Riders()
	if len(got) != 6 {
		t.Fatalf("%d rider row(s), want 6", len(got))
	}
	want := map[string]struct {
		load, cap, room, stops int
	}{
		"R-01": {1, 5, 4, 2},
		"R-02": {0, 4, 4, 0},
		"R-03": {2, 2, 0, 4},
		"R-04": {0, 5, 5, 0},
		"R-05": {0, 5, 5, 0},
		"R-06": {0, 3, 3, 0},
	}
	for _, row := range got {
		w := want[row.RiderID]
		if row.Load != w.load || row.Cap != w.cap || row.Room != w.room || row.Stops != w.stops {
			t.Errorf("%s = load %d / cap %d / room %d / stops %d, want %d / %d / %d / %d",
				row.RiderID, row.Load, row.Cap, row.Room, row.Stops,
				w.load, w.cap, w.room, w.stops)
		}
	}
}

func TestHoursReport(t *testing.T) {
	service, err := loadedReport(t)
	if err != nil {
		t.Fatalf("load the board: %v", err)
	}

	got := service.Hours()
	if len(got) != 3 {
		t.Fatalf("%d hour row(s), want 3", len(got))
	}
	want := []struct {
		hour, orders, feeFen, late int
		label                      string
	}{
		{10, 1, 300, 0, "10:00"},
		{11, 9, 3600, 5, "11:00"},
		{12, 8, 3600, 0, "12:00"},
	}
	for i, w := range want {
		if got[i].Hour != w.hour || got[i].Orders != w.orders ||
			got[i].FeeFen != w.feeFen || got[i].Late != w.late || got[i].Label != w.label {
			t.Errorf("hour %d = %+v, want %d orders / %d fen / %d late / %q",
				i, got[i], w.orders, w.feeFen, w.late, w.label)
		}
	}
}

func TestLateReport(t *testing.T) {
	service, err := loadedReport(t)
	if err != nil {
		t.Fatalf("load the board: %v", err)
	}

	got := service.Late()
	if len(got) != 5 {
		t.Fatalf("%d late order(s), want 5", len(got))
	}
	want := []string{"O-0013", "O-0002", "O-0009", "O-0004", "O-0010"}
	for i, id := range want {
		if got[i].OrderID != id {
			t.Errorf("late order %d is %s, want %s", i+1, got[i].OrderID, id)
		}
	}
}

func TestQueueReport(t *testing.T) {
	service, err := loadedReport(t)
	if err != nil {
		t.Fatalf("load the board: %v", err)
	}

	got := service.Queue()
	if len(got) != 6 {
		t.Fatalf("%d waiting order(s), want 6", len(got))
	}
	if got[0].OrderID != "O-0013" {
		t.Errorf("the head of the queue is %s, want O-0013", got[0].OrderID)
	}
}

func TestWindowReport(t *testing.T) {
	service, err := loadedReport(t)
	if err != nil {
		t.Fatalf("load the board: %v", err)
	}

	from, to := service.Window()
	if from.Hour() != 0 || from.Minute() != 0 {
		t.Errorf("the window opens at %02d:%02d, want 00:00", from.Hour(), from.Minute())
	}
	if to.Hour() != 12 || to.Minute() != 30 {
		t.Errorf("the window closes at %02d:%02d, want 12:30", to.Hour(), to.Minute())
	}
}
