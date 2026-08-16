package route_test

import (
	"strings"
	"testing"

	"songcan/internal/model"
	"songcan/internal/route"
)

func stop(orderID string, kind model.StopKind, zoneID string, hour, minute int) model.Stop {
	return model.Stop{
		OrderID: orderID,
		Kind:    kind,
		ZoneID:  zoneID,
		DueAt:   model.At(2026, 8, 16, hour, minute),
	}
}

func labels(r route.Route) string {
	return strings.Join(r.Labels(), " | ")
}

// held is a rider already carrying one order: pick it up at 12:24, drop it at
// 12:47.
func held(t *testing.T) route.Route {
	t.Helper()
	r, err := route.New("R-01", []model.Stop{
		stop("O-0006", model.StopPickUp, "Z-02", 12, 24),
		stop("O-0006", model.StopDrop, "Z-02", 12, 47),
	})
	if err != nil {
		t.Fatalf("build the route: %v", err)
	}
	return r
}

func TestRouteInsertAtTheFront(t *testing.T) {
	// A stop due before everything already on the route.
	got, err := held(t).Insert(stop("O-0009", model.StopPickUp, "Z-01", 11, 42))
	if err != nil {
		t.Fatalf("insert at the front: %v", err)
	}

	if got.Len() != 3 {
		t.Errorf("the route holds %d stop(s), want 3", got.Len())
	}
	want := "O-0009 取餐@Z-01 | O-0006 取餐@Z-02 | O-0006 送达@Z-02"
	if labels(got) != want {
		t.Errorf("the route came out\n  %s\nwant\n  %s\nmaking room has to move the tail towards the back",
			labels(got), want)
	}
	if got.Duplicates() != 0 {
		t.Errorf("the route holds %d duplicated stop(s)", got.Duplicates())
	}
	if !got.InDueOrder() {
		t.Error("the route is not in due order")
	}
}

func TestRouteInsertInTheMiddle(t *testing.T) {
	// A stop due between the two already there.
	got, err := held(t).Insert(stop("O-0009", model.StopDrop, "Z-01", 12, 35))
	if err != nil {
		t.Fatalf("insert in the middle: %v", err)
	}

	want := "O-0006 取餐@Z-02 | O-0009 送达@Z-01 | O-0006 送达@Z-02"
	if labels(got) != want {
		t.Errorf("the route came out\n  %s\nwant\n  %s", labels(got), want)
	}
	if got.Duplicates() != 0 {
		t.Errorf("the route holds %d duplicated stop(s)", got.Duplicates())
	}
}

func TestRouteInsertAtTheBack(t *testing.T) {
	got, err := held(t).Insert(stop("O-0009", model.StopDrop, "Z-01", 13, 5))
	if err != nil {
		t.Fatalf("insert at the back: %v", err)
	}
	want := "O-0006 取餐@Z-02 | O-0006 送达@Z-02 | O-0009 送达@Z-01"
	if labels(got) != want {
		t.Errorf("the route came out\n  %s\nwant\n  %s", labels(got), want)
	}
}

func TestRouteInsertIntoAnEmptyRoute(t *testing.T) {
	empty, err := route.New("R-04", nil)
	if err != nil {
		t.Fatalf("build an empty route: %v", err)
	}
	got, err := empty.Insert(stop("O-0013", model.StopPickUp, "Z-03", 11, 30))
	if err != nil {
		t.Fatalf("insert into an empty route: %v", err)
	}
	if got.Len() != 1 || labels(got) != "O-0013 取餐@Z-03" {
		t.Errorf("the route came out %q with %d stop(s), want one 取餐 stop", labels(got), got.Len())
	}
}

func TestRouteInsertKeepsEveryStopThatWasThere(t *testing.T) {
	// Five stops already on the route; a new one goes in at every position in
	// turn and nothing already there may be lost or copied.
	base, err := route.New("R-01", []model.Stop{
		stop("O-A", model.StopPickUp, "Z-01", 12, 0),
		stop("O-B", model.StopPickUp, "Z-02", 12, 10),
		stop("O-C", model.StopPickUp, "Z-03", 12, 20),
		stop("O-D", model.StopPickUp, "Z-04", 12, 30),
		stop("O-E", model.StopPickUp, "Z-05", 12, 40),
	})
	if err != nil {
		t.Fatalf("build the route: %v", err)
	}

	for _, when := range []struct {
		hour, minute int
		want         string
	}{
		{11, 55, "O-X | O-A | O-B | O-C | O-D | O-E"},
		{12, 5, "O-A | O-X | O-B | O-C | O-D | O-E"},
		{12, 15, "O-A | O-B | O-X | O-C | O-D | O-E"},
		{12, 25, "O-A | O-B | O-C | O-X | O-D | O-E"},
		{12, 35, "O-A | O-B | O-C | O-D | O-X | O-E"},
		{12, 45, "O-A | O-B | O-C | O-D | O-E | O-X"},
	} {
		got, err := base.Insert(stop("O-X", model.StopPickUp, "Z-01", when.hour, when.minute))
		if err != nil {
			t.Fatalf("insert at %02d:%02d: %v", when.hour, when.minute, err)
		}
		if got.Len() != 6 {
			t.Errorf("at %02d:%02d the route holds %d stop(s), want 6",
				when.hour, when.minute, got.Len())
		}
		if orders := strings.Join(got.Orders(), " | "); orders != when.want {
			t.Errorf("at %02d:%02d the route came out\n  %s\nwant\n  %s",
				when.hour, when.minute, orders, when.want)
		}
		if got.Duplicates() != 0 {
			t.Errorf("at %02d:%02d the route holds %d duplicated stop(s): %s",
				when.hour, when.minute, got.Duplicates(), labels(got))
		}
		if !got.InDueOrder() {
			t.Errorf("at %02d:%02d the route is not in due order: %s",
				when.hour, when.minute, labels(got))
		}
	}
}

func TestRouteInsertDoesNotTouchTheRouteItCameFrom(t *testing.T) {
	before := held(t)
	beforeLabels := labels(before)

	if _, err := before.Insert(stop("O-0009", model.StopPickUp, "Z-01", 11, 42)); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if labels(before) != beforeLabels {
		t.Errorf("inserting changed the route it came from: %s then %s", beforeLabels, labels(before))
	}
	if before.Len() != 2 {
		t.Errorf("the route it came from now holds %d stop(s), want 2", before.Len())
	}
}

func TestRouteInsertOfAWholeOrder(t *testing.T) {
	// This is what handing an order to a busy rider does: a pick up and a drop go
	// in, one after the other.
	got, err := held(t).InsertAll(
		stop("O-0009", model.StopPickUp, "Z-01", 11, 42),
		stop("O-0009", model.StopDrop, "Z-01", 12, 15),
	)
	if err != nil {
		t.Fatalf("insert a whole order: %v", err)
	}

	want := "O-0009 取餐@Z-01 | O-0009 送达@Z-01 | O-0006 取餐@Z-02 | O-0006 送达@Z-02"
	if labels(got) != want {
		t.Errorf("the route came out\n  %s\nwant\n  %s", labels(got), want)
	}
	if got.Len() != 4 {
		t.Errorf("the route holds %d stop(s), want 4", got.Len())
	}
	if got.Duplicates() != 0 {
		t.Errorf("the route holds %d duplicated stop(s)", got.Duplicates())
	}
	if !got.PickUpBeforeDrop() {
		t.Error("an order is dropped before it is picked up")
	}
	if orders := strings.Join(got.Orders(), ","); orders != "O-0009,O-0006" {
		t.Errorf("the route covers %s, want O-0009,O-0006", orders)
	}
}

func TestRouteInsertBuildsTheSameRouteWhateverTheOrder(t *testing.T) {
	// Six stops put in one at a time, in a jumbled order, come out the same as a
	// route built from all of them at once.
	stops := []model.Stop{
		stop("O-C", model.StopDrop, "Z-03", 12, 50),
		stop("O-A", model.StopPickUp, "Z-01", 12, 5),
		stop("O-B", model.StopDrop, "Z-02", 12, 40),
		stop("O-A", model.StopDrop, "Z-01", 12, 20),
		stop("O-C", model.StopPickUp, "Z-03", 12, 30),
		stop("O-B", model.StopPickUp, "Z-02", 12, 10),
	}

	atOnce, err := route.New("R-01", stops)
	if err != nil {
		t.Fatalf("build at once: %v", err)
	}
	oneAtATime, err := route.Route{RiderID: "R-01"}.InsertAll(stops...)
	if err != nil {
		t.Fatalf("build one at a time: %v", err)
	}

	if labels(oneAtATime) != labels(atOnce) {
		t.Errorf("inserting one at a time gave\n  %s\nbuilding at once gave\n  %s",
			labels(oneAtATime), labels(atOnce))
	}
	if oneAtATime.Len() != 6 {
		t.Errorf("the route holds %d stop(s), want 6", oneAtATime.Len())
	}
	if oneAtATime.Duplicates() != 0 {
		t.Errorf("the route holds %d duplicated stop(s)", oneAtATime.Duplicates())
	}
}

func TestRouteInsertOfALongRoute(t *testing.T) {
	// Twenty stops, each new one landing right at the front, which is the worst
	// case for making room.
	built := route.Route{RiderID: "R-01"}
	for i := 0; i < 20; i++ {
		var err error
		built, err = built.Insert(stop("O-"+string(rune('A'+i)), model.StopPickUp, "Z-01", 13, 40-i))
		if err != nil {
			t.Fatalf("insert %d: %v", i, err)
		}
	}

	if built.Len() != 20 {
		t.Errorf("the route holds %d stop(s), want 20", built.Len())
	}
	if built.Duplicates() != 0 {
		t.Errorf("the route holds %d duplicated stop(s): %s", built.Duplicates(), labels(built))
	}
	if !built.InDueOrder() {
		t.Errorf("the long route is not in due order: %s", labels(built))
	}
	if got := len(built.Orders()); got != 20 {
		t.Errorf("the route covers %d order(s), want 20", got)
	}
	if last := built.Stops[len(built.Stops)-1]; last.OrderID != "O-A" {
		t.Errorf("the final stop is %s, want O-A: the stop that was there first must survive",
			last.OrderID)
	}
}

func TestRouteInsertThenRemove(t *testing.T) {
	got, err := held(t).InsertAll(
		stop("O-0009", model.StopPickUp, "Z-01", 11, 42),
		stop("O-0009", model.StopDrop, "Z-01", 12, 15),
	)
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	trimmed, err := got.Remove("O-0009")
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if labels(trimmed) != labels(held(t)) {
		t.Errorf("after taking the order off again the route is\n  %s\nwant\n  %s",
			labels(trimmed), labels(held(t)))
	}
}

func TestRouteInsertMetres(t *testing.T) {
	zones := map[string]model.Zone{
		"Z-01": {ID: "Z-01", Index: 1},
		"Z-02": {ID: "Z-02", Index: 2},
		"Z-03": {ID: "Z-03", Index: 3},
	}
	got, err := route.New("R-01", []model.Stop{
		stop("O-A", model.StopPickUp, "Z-01", 12, 0),
		stop("O-A", model.StopDrop, "Z-03", 12, 30),
	})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if metres := got.Metres(zones); metres != 2*model.StepMetres {
		t.Errorf("the route is %d m, want %d", metres, 2*model.StepMetres)
	}

	withMiddle, err := got.Insert(stop("O-B", model.StopPickUp, "Z-02", 12, 15))
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if metres := withMiddle.Metres(zones); metres != 2*model.StepMetres {
		t.Errorf("with a stop in between the route is %d m, want %d", metres, 2*model.StepMetres)
	}
}

func TestRouteInsertRefusals(t *testing.T) {
	base := held(t)

	if _, err := route.New("", nil); err == nil {
		t.Error("a route with no rider was accepted")
	}
	if _, err := base.Insert(model.Stop{Kind: model.StopPickUp, ZoneID: "Z-01"}); err == nil {
		t.Error("a stop with no order was accepted")
	}
	if _, err := base.Insert(stop("O-0009", model.StopKind("nonsense"), "Z-01", 12, 0)); err == nil {
		t.Error("a stop of no known kind was accepted")
	}
	if _, err := base.Insert(model.Stop{OrderID: "O-0009", Kind: model.StopDrop, ZoneID: "Z-01"}); err == nil {
		t.Error("a stop with no due time was accepted")
	}
	if _, err := base.Remove(""); err == nil {
		t.Error("removing a stop with no order was accepted")
	}
	if got, err := base.Remove("O-9999"); err != nil {
		t.Errorf("removing an order that is not on the route: %v", err)
	} else if got.Len() != 2 {
		t.Errorf("removing an order that is not on the route left %d stop(s), want 2", got.Len())
	}
}
