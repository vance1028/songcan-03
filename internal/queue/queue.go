// Package queue puts the orders waiting for a rider into the order they should be
// handed out in.
//
// The board hands out late orders first, then the ones still inside their
// promise, then the ones the customer asked to have brought later; inside a tier
// the order that was placed first goes first, and two orders placed on the same
// minute are separated by their identifier so the queue never wobbles.
//
// That is one ordering with a tie break, not two orderings bolted together: a
// comparison has to decide the tier first and only look at the clock when the
// tiers are the same. A comparison that says "an earlier tier, or an earlier
// clock" is not an ordering at all — it can call a pair less than each other,
// and sort.Slice is free to hand back any permutation it likes when that
// happens.
package queue

import (
	"sort"
	"time"

	"songcan/internal/errs"
	"songcan/internal/model"
)

// Entry is one order waiting for a rider.
type Entry struct {
	OrderID string `json:"order_id"`
	ShopID  string `json:"shop_id"`
	ZoneID  string `json:"zone_id"`
	// Tier is how urgent the order is.
	Tier model.Tier `json:"tier"`
	// TierLabel is the tier the way the console prints it.
	TierLabel string `json:"tier_label"`
	// PlacedAt is when the customer placed it.
	PlacedAt time.Time `json:"placed_at"`
	// PromisedAt is when the board promised it.
	PromisedAt time.Time `json:"promised_at"`
	// WaitedMinutes is how long it has been waiting.
	WaitedMinutes int `json:"waited_minutes"`
	// TotalFen is what the customer pays altogether.
	TotalFen int `json:"total_fen"`
}

// Of turns a batch of orders into queue entries in the order they should be
// handed out.
func Of(orders []model.Order, now time.Time) []Entry {
	out := make([]Entry, 0, len(orders))
	for _, order := range orders {
		tier := order.TierAt(now)
		out = append(out, Entry{
			OrderID:       order.ID,
			ShopID:        order.ShopID,
			ZoneID:        order.ZoneID,
			Tier:          tier,
			TierLabel:     model.TierLabel(tier),
			PlacedAt:      order.PlacedAt,
			PromisedAt:    order.PromisedAt,
			WaitedMinutes: minutesBetween(order.PlacedAt, now),
			TotalFen:      order.TotalFen(),
		})
	}
	Sort(out)
	return out
}

// Sort puts the entries into the order they should be handed out in.
//
// The comparison decides the tier first and only reaches for the clock when both
// entries sit in the same tier, so it never calls a pair less than each other.
func Sort(entries []Entry) {
	sort.Slice(entries, func(i, j int) bool {
		return Before(entries[i], entries[j])
	})
}

// Before reports whether one entry is handed out before another.
//
// Tier first, then the clock, then the identifier. Each step is only reached
// when the step before it found the two equal, which is what makes this a real
// ordering rather than a bundle of preferences.
func Before(a, b Entry) bool {
	if a.Tier != b.Tier {
		return a.Tier < b.Tier
	}
	if !a.PlacedAt.Equal(b.PlacedAt) {
		return a.PlacedAt.Before(b.PlacedAt)
	}
	return a.OrderID < b.OrderID
}

// IDs hands back the identifiers in queue order.
func IDs(entries []Entry) []string {
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		out = append(out, entry.OrderID)
	}
	return out
}

// Sorted reports whether a batch of entries is really in queue order.
//
// It is the same comparison read the other way round: no entry may come before
// the one in front of it.
func Sorted(entries []Entry) bool {
	for i := 1; i < len(entries); i++ {
		if Before(entries[i], entries[i-1]) {
			return false
		}
	}
	return true
}

// TiersGrouped reports whether every tier forms one unbroken run.
//
// Whatever the clock says, all the late orders have to come before all the
// promised ones, and those before all the ones asked for later.
func TiersGrouped(entries []Entry) bool {
	seen := map[model.Tier]bool{}
	last := model.Tier(-1)
	for _, entry := range entries {
		if entry.Tier == last {
			continue
		}
		if seen[entry.Tier] {
			return false
		}
		seen[entry.Tier] = true
		last = entry.Tier
	}
	return true
}

// TierRun hands back the entries of one tier, in queue order.
func TierRun(entries []Entry, tier model.Tier) []Entry {
	out := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.Tier == tier {
			out = append(out, entry)
		}
	}
	return out
}

// Counts tallies how many entries sit in each tier.
func Counts(entries []Entry) map[model.Tier]int {
	out := map[model.Tier]int{}
	for _, entry := range entries {
		out[entry.Tier]++
	}
	return out
}

// First hands back the entry at the head of the queue.
func First(entries []Entry) (Entry, error) {
	if len(entries) == 0 {
		return Entry{}, errs.New(errs.CodeBadRequest, "the queue is empty")
	}
	return entries[0], nil
}

// Take hands back the first n entries of the queue.
func Take(entries []Entry, n int) ([]Entry, error) {
	if n <= 0 {
		return nil, errs.New(errs.CodeBadRequest, "take %d entry(ies)", n)
	}
	if n > len(entries) {
		n = len(entries)
	}
	out := make([]Entry, n)
	copy(out, entries[:n])
	return out, nil
}

func minutesBetween(from, to time.Time) int {
	if to.Before(from) {
		return 0
	}
	return int(to.Sub(from) / time.Minute)
}
