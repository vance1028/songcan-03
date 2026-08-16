// Package route keeps a rider's stops in the order they have to be visited.
//
// A route is held in due order, so a new stop goes in at the one position that
// keeps it that way. Making room for it means moving every stop from that
// position onwards one place to the right, and that has to be done from the back
// of the slice towards the front: walking forwards writes each stop over the one
// it has not read yet, which smears whatever sat at the insertion point over the
// whole tail and loses the last stop entirely. The standard way is copy, which
// handles overlapping slices for you.
package route

import (
	"sort"
	"time"

	"songcan/internal/errs"
	"songcan/internal/model"
)

// Route is one rider's list of stops, held in due order.
type Route struct {
	RiderID string       `json:"rider_id"`
	Stops   []model.Stop `json:"stops"`
}

// New builds a route out of stops, putting them into due order.
func New(riderID string, stops []model.Stop) (Route, error) {
	if riderID == "" {
		return Route{}, errs.New(errs.CodeBadRequest, "a route with no rider")
	}
	kept := make([]model.Stop, len(stops))
	copy(kept, stops)
	sort.SliceStable(kept, func(i, j int) bool {
		if !kept[i].DueAt.Equal(kept[j].DueAt) {
			return kept[i].DueAt.Before(kept[j].DueAt)
		}
		if kept[i].OrderID != kept[j].OrderID {
			return kept[i].OrderID < kept[j].OrderID
		}
		return kept[i].Kind == model.StopPickUp && kept[j].Kind == model.StopDrop
	})
	return Route{RiderID: riderID, Stops: kept}, nil
}

// Len is how many stops the route holds.
func (r Route) Len() int {
	return len(r.Stops)
}

// Where works out the position a stop belongs at to keep the route in due order.
//
// It is the first position whose stop is due later than the new one; a stop due
// at the very same instant goes behind the ones already there, so a route built
// stop by stop comes out the same as one built in one go.
func (r Route) Where(stop model.Stop) int {
	at := len(r.Stops)
	for i, held := range r.Stops {
		if held.DueAt.After(stop.DueAt) {
			at = i
			break
		}
	}
	return at
}

// Insert puts a stop into the route at the position that keeps it in due order.
//
// Room is made by moving the tail one place to the right with copy, which reads
// the overlapping range correctly whichever way it overlaps.
func (r Route) Insert(stop model.Stop) (Route, error) {
	if stop.OrderID == "" {
		return Route{}, errs.New(errs.CodeBadRequest, "insert a stop with no order")
	}
	if stop.Kind != model.StopPickUp && stop.Kind != model.StopDrop {
		return Route{}, errs.New(errs.CodeBadRequest,
			"insert %s: %q is not a kind of stop", stop.OrderID, stop.Kind)
	}
	if stop.DueAt.IsZero() {
		return Route{}, errs.New(errs.CodeBadRequest,
			"insert %s: say when the rider should be there", stop.OrderID)
	}

	at := r.Where(stop)

	stops := make([]model.Stop, len(r.Stops)+1)
	copy(stops, r.Stops[:at])
	copy(stops[at+1:], r.Stops[at:])
	stops[at] = stop

	return Route{RiderID: r.RiderID, Stops: stops}, nil
}

// InsertAll puts several stops in, one after another.
func (r Route) InsertAll(stops ...model.Stop) (Route, error) {
	out := r
	for _, stop := range stops {
		next, err := out.Insert(stop)
		if err != nil {
			return Route{}, err
		}
		out = next
	}
	return out, nil
}

// Remove takes every stop of one order off the route.
func (r Route) Remove(orderID string) (Route, error) {
	if orderID == "" {
		return Route{}, errs.New(errs.CodeBadRequest, "remove a stop with no order")
	}
	kept := make([]model.Stop, 0, len(r.Stops))
	for _, stop := range r.Stops {
		if stop.OrderID == orderID {
			continue
		}
		kept = append(kept, stop)
	}
	return Route{RiderID: r.RiderID, Stops: kept}, nil
}

// InDueOrder reports whether the route is really in due order.
func (r Route) InDueOrder() bool {
	for i := 1; i < len(r.Stops); i++ {
		if r.Stops[i].DueAt.Before(r.Stops[i-1].DueAt) {
			return false
		}
	}
	return true
}

// Orders hands back the orders on the route, in the order they first appear.
func (r Route) Orders() []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(r.Stops))
	for _, stop := range r.Stops {
		if seen[stop.OrderID] {
			continue
		}
		seen[stop.OrderID] = true
		out = append(out, stop.OrderID)
	}
	return out
}

// Labels prints every stop the way the console does.
func (r Route) Labels() []string {
	out := make([]string, 0, len(r.Stops))
	for _, stop := range r.Stops {
		out = append(out, stop.Label())
	}
	return out
}

// Duplicates counts the stops that appear more than once.
//
// A route built by inserting stops one at a time never has any: every insert adds
// exactly one stop and moves the others, it does not copy them.
func (r Route) Duplicates() int {
	seen := map[string]int{}
	for _, stop := range r.Stops {
		seen[stop.OrderID+"/"+string(stop.Kind)]++
	}
	extra := 0
	for _, n := range seen {
		if n > 1 {
			extra += n - 1
		}
	}
	return extra
}

// PickUpBeforeDrop reports whether every order is picked up before it is dropped.
func (r Route) PickUpBeforeDrop() bool {
	pickedUp := map[string]bool{}
	for _, stop := range r.Stops {
		switch stop.Kind {
		case model.StopPickUp:
			pickedUp[stop.OrderID] = true
		case model.StopDrop:
			if !pickedUp[stop.OrderID] {
				return false
			}
		}
	}
	return true
}

// Metres works out how far the rider rides along the route.
func (r Route) Metres(zones map[string]model.Zone) int {
	total := 0
	for i := 1; i < len(r.Stops); i++ {
		from, okFrom := zones[r.Stops[i-1].ZoneID]
		to, okTo := zones[r.Stops[i].ZoneID]
		if !okFrom || !okTo {
			continue
		}
		total += from.MetresTo(to)
	}
	return total
}

// LastDue is when the rider is due at the final stop.
func (r Route) LastDue() time.Time {
	if len(r.Stops) == 0 {
		return time.Time{}
	}
	return r.Stops[len(r.Stops)-1].DueAt
}
