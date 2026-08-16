package queue_test

import (
	"strings"
	"testing"
	"time"

	"songcan/internal/model"
	"songcan/internal/queue"
)

func now() time.Time {
	return model.At(2026, 8, 16, 12, 30)
}

// order builds a waiting order.
func order(id string, placedHour, placedMinute, promisedHour, promisedMinute int, asked bool) model.Order {
	return model.Order{
		ID:         id,
		ShopID:     "S-001",
		ZoneID:     "Z-01",
		PlacedAt:   model.At(2026, 8, 16, placedHour, placedMinute),
		PromisedAt: model.At(2026, 8, 16, promisedHour, promisedMinute),
		FoodFen:    1000,
		FeeFen:     300,
		State:      model.OrderWaiting,
		Asked:      asked,
	}
}

// theSix is the demonstration board's waiting orders, in the order the store
// hands them over: by identifier.
//
// Two of them were asked for later and were placed before every late one, which
// is the pair a comparison has to keep in the right tier whatever the clock says.
func theSix() []model.Order {
	return []model.Order{
		order("O-0009", 11, 30, 12, 15, false),
		order("O-0010", 11, 44, 12, 29, false),
		order("O-0011", 12, 12, 12, 57, false),
		order("O-0012", 11, 5, 13, 3, true),
		order("O-0013", 11, 15, 12, 0, false),
		order("O-0014", 10, 50, 13, 30, true),
	}
}

func ids(entries []queue.Entry) string {
	return strings.Join(queue.IDs(entries), ",")
}

func TestQueueOrderOfTheWholeBoard(t *testing.T) {
	got := queue.Of(theSix(), now())

	want := "O-0013,O-0009,O-0010,O-0011,O-0014,O-0012"
	if ids(got) != want {
		t.Errorf("the queue came out %s, want %s: the tier decides first and the clock only breaks a tie",
			ids(got), want)
	}
	if !queue.Sorted(got) {
		t.Error("the queue is not in the order the board hands orders out in")
	}
	if !queue.TiersGrouped(got) {
		t.Error("the tiers do not each form one unbroken run")
	}
}

func TestQueueOrderPutsEveryLateOrderFirst(t *testing.T) {
	got := queue.Of(theSix(), now())

	for i, entry := range got {
		if entry.Tier == model.TierLate && i >= 3 {
			t.Errorf("%s has already missed its promise but sits at position %d", entry.OrderID, i+1)
		}
		if entry.Tier == model.TierEasy && i < 3 {
			t.Errorf("%s was asked for later but sits at position %d, ahead of a late order",
				entry.OrderID, i+1)
		}
	}
	if head := got[0]; head.Tier != model.TierLate {
		t.Errorf("the head of the queue is %s (%s), want a late order",
			head.OrderID, head.TierLabel)
	}
}

func TestQueueOrderOfEveryTierPair(t *testing.T) {
	// One order of each tier, each placed later than the tier above it, so the
	// clock and the tier disagree on every pair.
	late := order("O-A", 11, 55, 12, 10, false)
	promised := order("O-B", 11, 30, 12, 50, false)
	easy := order("O-C", 10, 40, 13, 40, true)

	for _, batch := range [][]model.Order{
		{late, promised, easy},
		{easy, promised, late},
		{promised, easy, late},
		{easy, late, promised},
		{promised, late, easy},
		{late, easy, promised},
	} {
		got := queue.Of(batch, now())
		if want := "O-A,O-B,O-C"; ids(got) != want {
			t.Errorf("the queue came out %s, want %s", ids(got), want)
		}
	}
}

func TestQueueOrderInsideOneTier(t *testing.T) {
	// Three late orders, placed out of order.
	batch := []model.Order{
		order("O-C", 11, 50, 12, 5, false),
		order("O-A", 11, 10, 12, 0, false),
		order("O-B", 11, 30, 12, 2, false),
	}
	got := queue.Of(batch, now())
	if want := "O-A,O-B,O-C"; ids(got) != want {
		t.Errorf("inside one tier the queue came out %s, want %s", ids(got), want)
	}
}

func TestQueueOrderOfTiesOnTheSameMinute(t *testing.T) {
	// Same tier, same minute: the identifier settles it, so the queue never
	// wobbles between runs.
	batch := []model.Order{
		order("O-C", 11, 30, 12, 0, false),
		order("O-A", 11, 30, 12, 0, false),
		order("O-B", 11, 30, 12, 0, false),
	}
	first := ids(queue.Of(batch, now()))
	if want := "O-A,O-B,O-C"; first != want {
		t.Errorf("ties came out %s, want %s", first, want)
	}
	for i := 0; i < 5; i++ {
		if got := ids(queue.Of(batch, now())); got != first {
			t.Errorf("run %d came out %s, want %s", i+2, got, first)
		}
	}
}

func TestQueueOrderOfALongBoard(t *testing.T) {
	// Twenty orders is past the point where a sort switches strategy, so a
	// comparison that is not an ordering shows up here even more plainly.
	batch := make([]model.Order, 0, 20)
	for i := 0; i < 20; i++ {
		id := "O-" + string(rune('A'+i))
		switch i % 3 {
		case 0:
			// Asked for later, and placed early.
			batch = append(batch, order(id, 10, i, 14, 0, true))
		case 1:
			// Already late, placed in the middle of the run.
			batch = append(batch, order(id, 11, 30+i, 12, 0, false))
		default:
			// Still inside its promise, placed last.
			batch = append(batch, order(id, 12, 20, 13, 20, false))
		}
	}

	got := queue.Of(batch, now())
	if len(got) != len(batch) {
		t.Fatalf("the queue holds %d entry(ies), want %d", len(got), len(batch))
	}
	if !queue.Sorted(got) {
		t.Errorf("the queue of %d is not in order: %s", len(batch), ids(got))
	}
	if !queue.TiersGrouped(got) {
		t.Errorf("the tiers of a queue of %d do not form unbroken runs: %s", len(batch), ids(got))
	}
	counts := queue.Counts(got)
	if counts[model.TierEasy] != 7 || counts[model.TierLate] != 7 || counts[model.TierPromised] != 6 {
		t.Errorf("the tiers came out late %d / promised %d / easy %d, want 7 / 6 / 7",
			counts[model.TierLate], counts[model.TierPromised], counts[model.TierEasy])
	}
}

func TestQueueOrderIsTransitive(t *testing.T) {
	// A real ordering never says two entries come before each other, and never
	// says a < b, b < c and c < a.
	entries := queue.Of(theSix(), now())
	for i := range entries {
		for j := range entries {
			if i == j {
				continue
			}
			if queue.Before(entries[i], entries[j]) && queue.Before(entries[j], entries[i]) {
				t.Errorf("%s and %s each come before the other",
					entries[i].OrderID, entries[j].OrderID)
			}
		}
	}
	for i := range entries {
		for j := range entries {
			for k := range entries {
				if queue.Before(entries[i], entries[j]) && queue.Before(entries[j], entries[k]) {
					if !queue.Before(entries[i], entries[k]) {
						t.Errorf("%s before %s before %s, but %s does not come before %s",
							entries[i].OrderID, entries[j].OrderID, entries[k].OrderID,
							entries[i].OrderID, entries[k].OrderID)
					}
				}
			}
		}
	}
}

func TestQueueOrderSortIsIdempotent(t *testing.T) {
	once := queue.Of(theSix(), now())
	twice := make([]queue.Entry, len(once))
	copy(twice, once)
	queue.Sort(twice)
	if ids(twice) != ids(once) {
		t.Errorf("sorting an already sorted queue changed it: %s then %s", ids(once), ids(twice))
	}
	// And sorting the reverse of it gives the same answer.
	backwards := make([]queue.Entry, 0, len(once))
	for i := len(once) - 1; i >= 0; i-- {
		backwards = append(backwards, once[i])
	}
	queue.Sort(backwards)
	if ids(backwards) != ids(once) {
		t.Errorf("sorting the queue backwards gave %s, want %s", ids(backwards), ids(once))
	}
}

func TestQueueOrderTierRunsAndCounts(t *testing.T) {
	entries := queue.Of(theSix(), now())

	if got := ids(queue.TierRun(entries, model.TierLate)); got != "O-0013,O-0009,O-0010" {
		t.Errorf("the late run is %s, want O-0013,O-0009,O-0010", got)
	}
	if got := ids(queue.TierRun(entries, model.TierPromised)); got != "O-0011" {
		t.Errorf("the promised run is %s, want O-0011", got)
	}
	if got := ids(queue.TierRun(entries, model.TierEasy)); got != "O-0014,O-0012" {
		t.Errorf("the asked for later run is %s, want O-0014,O-0012", got)
	}

	counts := queue.Counts(entries)
	if counts[model.TierLate] != 3 || counts[model.TierPromised] != 1 || counts[model.TierEasy] != 2 {
		t.Errorf("the tiers came out late %d / promised %d / easy %d, want 3 / 1 / 2",
			counts[model.TierLate], counts[model.TierPromised], counts[model.TierEasy])
	}
}

func TestQueueOrderHeadAndTake(t *testing.T) {
	entries := queue.Of(theSix(), now())

	head, err := queue.First(entries)
	if err != nil {
		t.Fatalf("read the head: %v", err)
	}
	if head.OrderID != "O-0013" {
		t.Errorf("the head is %s, want O-0013", head.OrderID)
	}

	three, err := queue.Take(entries, 3)
	if err != nil {
		t.Fatalf("take three: %v", err)
	}
	if got := ids(three); got != "O-0013,O-0009,O-0010" {
		t.Errorf("the first three are %s, want O-0013,O-0009,O-0010", got)
	}
	for _, entry := range three {
		if entry.Tier != model.TierLate {
			t.Errorf("%s is %s but was taken in the first three", entry.OrderID, entry.TierLabel)
		}
	}
}

func TestQueueOrderWaitedMinutes(t *testing.T) {
	entries := queue.Of(theSix(), now())
	want := map[string]int{
		"O-0009": 60, "O-0010": 46, "O-0011": 18,
		"O-0012": 85, "O-0013": 75, "O-0014": 100,
	}
	for _, entry := range entries {
		if got := want[entry.OrderID]; entry.WaitedMinutes != got {
			t.Errorf("%s waited %d minute(s), want %d", entry.OrderID, entry.WaitedMinutes, got)
		}
	}
}

func TestQueueOrderRefusals(t *testing.T) {
	if _, err := queue.First(nil); err == nil {
		t.Error("the head of an empty queue was handed over")
	}
	if _, err := queue.Take(queue.Of(theSix(), now()), 0); err == nil {
		t.Error("taking no entries was accepted")
	}
	if _, err := queue.Take(queue.Of(theSix(), now()), -1); err == nil {
		t.Error("taking a negative number of entries was accepted")
	}
	all, err := queue.Take(queue.Of(theSix(), now()), 99)
	if err != nil {
		t.Fatalf("take more than there are: %v", err)
	}
	if len(all) != 6 {
		t.Errorf("taking 99 of 6 gave %d", len(all))
	}
	if got := queue.Of(nil, now()); len(got) != 0 {
		t.Errorf("an empty board gave %d entry(ies)", len(got))
	}
}
