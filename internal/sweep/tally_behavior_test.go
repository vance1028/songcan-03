package sweep_test

import (
	"fmt"
	"testing"

	"songcan/internal/model"
	"songcan/internal/seed"
	"songcan/internal/store"
	"songcan/internal/sweep"
)

func loaded(t *testing.T) *store.Store {
	t.Helper()
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration board: %v", err)
	}
	return st
}

func TestSweepTallyOfTheWholeCity(t *testing.T) {
	round, err := sweep.New(loaded(t)).Run("调度员甲")
	if err != nil {
		t.Fatalf("look the city over: %v", err)
	}

	if len(round.Zones) != 5 {
		t.Fatalf("the sweep covered %d zone(s), want 5", len(round.Zones))
	}
	if round.Waiting != 6 {
		t.Errorf("the city has %d order(s) waiting, want 6", round.Waiting)
	}
	if round.Late != 3 {
		t.Errorf("%d waiting order(s) have missed their promise, want 3", round.Late)
	}
	if round.Room != 13 {
		t.Errorf("the city's riders have room for %d more order(s), want 13", round.Room)
	}
	if round.ShortZones != 1 {
		t.Errorf("%d zone(s) are short of riders, want 1", round.ShortZones)
	}
	if got := round.CurvePlaces(); got != 5*sweep.HoursOfDay {
		t.Errorf("the city's hourly curve holds %d place(s), want %d: every hour of every zone",
			got, 5*sweep.HoursOfDay)
	}
	if hour, orders := round.PeakHour(); hour != 11 || orders != 9 {
		t.Errorf("the city peaked at %02d:00 with %d order(s), want 11:00 with 9", hour, orders)
	}
}

func TestSweepTallyBuildsTheHourlyCurve(t *testing.T) {
	round, err := sweep.New(loaded(t)).Run("调度员甲")
	if err != nil {
		t.Fatalf("look the city over: %v", err)
	}

	// Every zone has a place for every hour, zero included.
	for _, zoneID := range []string{"Z-01", "Z-02", "Z-03", "Z-04", "Z-05"} {
		for hour := 0; hour < sweep.HoursOfDay; hour++ {
			key := sweep.CurveKey(zoneID, hour)
			if _, ok := round.CurveByZoneHour[key]; !ok {
				t.Errorf("the curve has no place for %s", key)
			}
		}
	}

	want := map[string]int{
		"Z-01/10": 1, "Z-01/11": 2, "Z-01/12": 0,
		"Z-02/11": 1, "Z-02/12": 3,
		"Z-03/11": 3, "Z-03/12": 2,
		"Z-04/11": 3, "Z-04/12": 1,
		"Z-05/11": 0, "Z-05/12": 2,
	}
	for key, orders := range want {
		if got := round.CurveByZoneHour[key]; got != orders {
			t.Errorf("the curve says %s took %d order(s), want %d", key, got, orders)
		}
	}

	total := 0
	for _, n := range round.CurveByZoneHour {
		total += n
	}
	if total != 18 {
		t.Errorf("the curve adds up to %d order(s), want 18", total)
	}
}

func TestSweepTallyIsPerZone(t *testing.T) {
	round, err := sweep.New(loaded(t)).Run("调度员甲")
	if err != nil {
		t.Fatalf("look the city over: %v", err)
	}

	wantWaiting := map[string]int{"Z-01": 2, "Z-02": 1, "Z-03": 2, "Z-04": 1, "Z-05": 0}
	wantRoom := map[string]int{"Z-01": 4, "Z-02": 4, "Z-03": 5, "Z-04": 0, "Z-05": 0}

	if len(round.WaitingByZone) != len(wantWaiting) {
		t.Errorf("the waiting tally holds %d zone(s), want %d",
			len(round.WaitingByZone), len(wantWaiting))
	}
	for zoneID, want := range wantWaiting {
		if got := round.WaitingByZone[zoneID]; got != want {
			t.Errorf("%s has %d order(s) waiting, want %d", zoneID, got, want)
		}
	}
	for zoneID, want := range wantRoom {
		if got := round.RoomByZone[zoneID]; got != want {
			t.Errorf("%s has room for %d more order(s), want %d", zoneID, got, want)
		}
	}
}

func TestSweepTallyKeepsTheZonesInRingOrder(t *testing.T) {
	round, err := sweep.New(loaded(t)).Run("调度员甲")
	if err != nil {
		t.Fatalf("look the city over: %v", err)
	}

	want := []string{"Z-01", "Z-02", "Z-03", "Z-04", "Z-05"}
	if len(round.Zones) != len(want) {
		t.Fatalf("the sweep covered %d zone(s), want %d: every zone has to come back",
			len(round.Zones), len(want))
	}
	for i, zoneID := range want {
		if round.Zones[i].ZoneID != zoneID {
			t.Errorf("zone %d of the sweep is %s, want %s", i+1, round.Zones[i].ZoneID, zoneID)
		}
	}
}

func TestSweepTallyOverManyRuns(t *testing.T) {
	// The sweep fans out over the zones, so a run has to come back with the same
	// figures every time however the goroutines are scheduled.
	st := loaded(t)
	service := sweep.New(st)

	first, err := service.Run("调度员甲")
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	for i := 0; i < 30; i++ {
		got, err := service.Run("调度员甲")
		if err != nil {
			t.Fatalf("run %d: %v", i+2, err)
		}
		if len(got.Zones) != len(first.Zones) {
			t.Fatalf("run %d covered %d zone(s), want %d", i+2, len(got.Zones), len(first.Zones))
		}
		if got.Waiting != first.Waiting || got.Late != first.Late || got.Room != first.Room {
			t.Errorf("run %d gave waiting %d / late %d / room %d, want %d / %d / %d",
				i+2, got.Waiting, got.Late, got.Room, first.Waiting, first.Late, first.Room)
		}
		if len(got.WaitingByZone) != len(first.WaitingByZone) {
			t.Errorf("run %d tallied %d zone(s), want %d",
				i+2, len(got.WaitingByZone), len(first.WaitingByZone))
		}
		for zoneID, want := range first.WaitingByZone {
			if got.WaitingByZone[zoneID] != want {
				t.Errorf("run %d: %s has %d order(s) waiting, want %d",
					i+2, zoneID, got.WaitingByZone[zoneID], want)
			}
		}
		for zoneID, want := range first.RoomByZone {
			if got.RoomByZone[zoneID] != want {
				t.Errorf("run %d: %s has room for %d, want %d",
					i+2, zoneID, got.RoomByZone[zoneID], want)
			}
		}
		if got.CurvePlaces() != first.CurvePlaces() {
			t.Errorf("run %d built a curve of %d place(s), want %d",
				i+2, got.CurvePlaces(), first.CurvePlaces())
		}
		for key, want := range first.CurveByZoneHour {
			if got.CurveByZoneHour[key] != want {
				t.Errorf("run %d: the curve says %s took %d order(s), want %d",
					i+2, key, got.CurveByZoneHour[key], want)
			}
		}
	}
}

func TestSweepTallyOfAWideCity(t *testing.T) {
	// Forty zones, so the sweep starts forty goroutines at once.
	st := store.New(model.At(2026, 8, 16, 12, 30))
	for i := 0; i < 40; i++ {
		zoneID := fmt.Sprintf("Z-%02d", i+1)
		if err := st.PutZone(model.Zone{ID: zoneID, Name: zoneID, Index: i + 1, Households: 100}); err != nil {
			t.Fatalf("put %s: %v", zoneID, err)
		}
		if err := st.PutShop(model.Shop{
			ID: fmt.Sprintf("S-%03d", i+1), Name: "店", ZoneID: zoneID,
			State: model.ShopOpen, PrepMinutes: 10,
		}); err != nil {
			t.Fatalf("put a shop in %s: %v", zoneID, err)
		}
		if err := st.PutRider(model.Rider{
			ID: fmt.Sprintf("R-%02d", i+1), Name: "骑手", ZoneID: zoneID,
			State: model.RiderIdle, Load: 0, Cap: 2,
		}); err != nil {
			t.Fatalf("put a rider in %s: %v", zoneID, err)
		}
		if err := st.PutOrder(model.Order{
			ID: fmt.Sprintf("O-%04d", i+1), ShopID: fmt.Sprintf("S-%03d", i+1), ZoneID: zoneID,
			PlacedAt: model.At(2026, 8, 16, 12, 0), PromisedAt: model.At(2026, 8, 16, 12, 45),
			FoodFen: 1000, FeeFen: 300, State: model.OrderWaiting,
		}); err != nil {
			t.Fatalf("put an order in %s: %v", zoneID, err)
		}
	}

	round, err := sweep.New(st).Run("调度员甲")
	if err != nil {
		t.Fatalf("look the wide city over: %v", err)
	}
	if len(round.Zones) != 40 {
		t.Errorf("the sweep covered %d zone(s), want 40", len(round.Zones))
	}
	if len(round.WaitingByZone) != 40 {
		t.Errorf("the waiting tally holds %d zone(s), want 40", len(round.WaitingByZone))
	}
	if len(round.RoomByZone) != 40 {
		t.Errorf("the room tally holds %d zone(s), want 40", len(round.RoomByZone))
	}
	if round.Waiting != 40 {
		t.Errorf("the wide city has %d order(s) waiting, want 40", round.Waiting)
	}
	if round.Room != 80 {
		t.Errorf("the wide city has room for %d, want 80", round.Room)
	}
	for i := 0; i < 40; i++ {
		zoneID := fmt.Sprintf("Z-%02d", i+1)
		if got := round.WaitingByZone[zoneID]; got != 1 {
			t.Errorf("%s has %d order(s) waiting, want 1", zoneID, got)
		}
		if got := round.RoomByZone[zoneID]; got != 2 {
			t.Errorf("%s has room for %d, want 2", zoneID, got)
		}
	}
	if got := round.CurvePlaces(); got != 40*sweep.HoursOfDay {
		t.Errorf("the wide city's curve holds %d place(s), want %d", got, 40*sweep.HoursOfDay)
	}
	if hour, orders := round.PeakHour(); hour != 12 || orders != 40 {
		t.Errorf("the wide city peaked at %02d:00 with %d order(s), want 12:00 with 40",
			hour, orders)
	}
}

func TestSweepTallyOfAWideCityOverManyRuns(t *testing.T) {
	st := store.New(model.At(2026, 8, 16, 12, 30))
	for i := 0; i < 32; i++ {
		zoneID := fmt.Sprintf("Z-%02d", i+1)
		if err := st.PutZone(model.Zone{ID: zoneID, Name: zoneID, Index: i + 1}); err != nil {
			t.Fatalf("put %s: %v", zoneID, err)
		}
	}
	service := sweep.New(st)
	for i := 0; i < 20; i++ {
		round, err := service.Run("调度员甲")
		if err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
		if len(round.Zones) != 32 {
			t.Fatalf("run %d covered %d zone(s), want 32", i+1, len(round.Zones))
		}
		if len(round.WaitingByZone) != 32 || len(round.RoomByZone) != 32 {
			t.Fatalf("run %d tallied %d waiting and %d room zone(s), want 32 and 32",
				i+1, len(round.WaitingByZone), len(round.RoomByZone))
		}
		if got := round.CurvePlaces(); got != 32*sweep.HoursOfDay {
			t.Fatalf("run %d built a curve of %d place(s), want %d",
				i+1, got, 32*sweep.HoursOfDay)
		}
	}
}

func TestSweepTallyFindsTheBusiestZones(t *testing.T) {
	round, err := sweep.New(loaded(t)).Run("调度员甲")
	if err != nil {
		t.Fatalf("look the city over: %v", err)
	}

	busiest := round.Busiest()
	want := []string{"Z-04", "Z-01", "Z-03", "Z-02"}
	if len(busiest) != len(want) {
		t.Fatalf("%d zone(s) have orders waiting, want %d", len(busiest), len(want))
	}
	for i, zoneID := range want {
		if busiest[i].ZoneID != zoneID {
			t.Errorf("zone %d by pressure is %s, want %s", i+1, busiest[i].ZoneID, zoneID)
		}
	}
	if busiest[0].Pressure != 100 || !busiest[0].Short {
		t.Errorf("%s is at %d%% pressure and short=%v, want 100%% and short",
			busiest[0].ZoneID, busiest[0].Pressure, busiest[0].Short)
	}
}

func TestSweepTallyOfOneZone(t *testing.T) {
	round, err := sweep.New(loaded(t)).Run("调度员甲")
	if err != nil {
		t.Fatalf("look the city over: %v", err)
	}

	var found *sweep.Finding
	for i := range round.Zones {
		if round.Zones[i].ZoneID == "Z-03" {
			found = &round.Zones[i]
		}
	}
	if found == nil {
		t.Fatal("Z-03 is missing from the sweep")
	}
	if found.Shops != 2 || found.Taking != 2 {
		t.Errorf("Z-03 has %d shop(s), %d taking, want 2 and 2", found.Shops, found.Taking)
	}
	if found.Riders != 2 || found.OnDuty != 2 {
		t.Errorf("Z-03 has %d rider(s), %d on duty, want 2 and 2", found.Riders, found.OnDuty)
	}
	if found.Room != 5 {
		t.Errorf("Z-03 has room for %d, want 5", found.Room)
	}
	if found.Waiting != 2 || found.Late != 1 {
		t.Errorf("Z-03 has %d waiting and %d late, want 2 and 1", found.Waiting, found.Late)
	}
	if found.Short {
		t.Error("Z-03 is reported short of riders")
	}
	if found.Hours[11] != 3 || found.Hours[12] != 2 || found.Hours[10] != 0 {
		t.Errorf("Z-03's hourly curve reads 10:00 %d / 11:00 %d / 12:00 %d, want 0 / 3 / 2",
			found.Hours[10], found.Hours[11], found.Hours[12])
	}
}

func TestSweepTallyOfAnEmptyCity(t *testing.T) {
	round, err := sweep.New(store.New(model.At(2026, 8, 16, 12, 30))).Run("调度员甲")
	if err != nil {
		t.Fatalf("look an empty city over: %v", err)
	}
	if len(round.Zones) != 0 {
		t.Errorf("an empty city gave %d zone(s)", len(round.Zones))
	}
	if round.WaitingByZone == nil || round.RoomByZone == nil {
		t.Error("an empty city gave no tallies at all")
	}
	if len(round.WaitingByZone) != 0 || len(round.RoomByZone) != 0 {
		t.Errorf("an empty city tallied %d waiting and %d room zone(s)",
			len(round.WaitingByZone), len(round.RoomByZone))
	}
	if round.CurvePlaces() != 0 {
		t.Errorf("an empty city built a curve of %d place(s)", round.CurvePlaces())
	}
	if hour, orders := round.PeakHour(); hour != 0 || orders != 0 {
		t.Errorf("an empty city peaked at %02d:00 with %d order(s), want 00:00 with 0",
			hour, orders)
	}
}

func TestSweepTallyQueue(t *testing.T) {
	entries := sweep.New(loaded(t)).Queue()
	if len(entries) != 6 {
		t.Fatalf("the city queue holds %d entry(ies), want 6", len(entries))
	}
	if entries[0].OrderID != "O-0013" {
		t.Errorf("the head of the city queue is %s, want O-0013", entries[0].OrderID)
	}
}

func TestSweepTallyRefusals(t *testing.T) {
	if _, err := sweep.New(loaded(t)).Run(""); err == nil {
		t.Error("a sweep with nobody looking was accepted")
	}
}
