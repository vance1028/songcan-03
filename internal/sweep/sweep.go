// Package sweep looks over every trading zone at once and reports what the board
// can carry there.
//
// One goroutine per zone keeps a busy lunchtime sweep quick. Each goroutine works
// out its own zone's figures on its own stack, which is safe, and then has to get
// them back to the caller. Go maps are not safe for two goroutines to write at the
// same time — the runtime notices and stops the whole process rather than let the
// map rot — so the findings come back over a channel and one goroutine, the
// caller's, is the only one that ever writes the tallies.
package sweep

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"songcan/internal/errs"
	"songcan/internal/model"
	"songcan/internal/queue"
	"songcan/internal/store"
)

// Service looks the zones over.
type Service struct {
	store *store.Store
}

// New builds a sweep service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// Finding is what one zone looks like.
type Finding struct {
	ZoneID string `json:"zone_id"`
	Name   string `json:"name"`
	// Shops is how many shops sit in the zone.
	Shops int `json:"shops"`
	// Taking is how many of them are taking orders.
	Taking int `json:"taking"`
	// Riders is how many riders are based in the zone.
	Riders int `json:"riders"`
	// OnDuty is how many of them are on duty.
	OnDuty int `json:"on_duty"`
	// Room is how many more orders those riders will take altogether.
	Room int `json:"room"`
	// Waiting is how many orders are waiting to be handed out in the zone.
	Waiting int `json:"waiting"`
	// Late is how many of those have already missed their promise.
	Late int `json:"late"`
	// Pressure is how many waiting orders there are per unit of room.
	Pressure int `json:"pressure"`
	// Short reports whether the zone has less room than it has orders waiting.
	Short bool `json:"short"`
	// Hours is how many orders the zone took in each hour of the day. Every hour
	// gets a place of its own, zero included, so a curve drawn from it has no gaps.
	Hours [HoursOfDay]int `json:"hours"`
}

// HoursOfDay is how many places an hourly curve has.
const HoursOfDay = 24

// Round is what one sweep over the whole city produced.
type Round struct {
	// Zones is every zone's figures, ordered by their place on the ring road.
	Zones []Finding `json:"zones"`
	// Waiting is how many orders are waiting across the city.
	Waiting int `json:"waiting"`
	// Late is how many of those have missed their promise.
	Late int `json:"late"`
	// Room is how much room the city's riders have altogether.
	Room int `json:"room"`
	// ShortZones is how many zones are short of riders.
	ShortZones int `json:"short_zones"`
	// WaitingByZone is the waiting count per zone.
	WaitingByZone map[string]int `json:"waiting_by_zone"`
	// RoomByZone is the room per zone.
	RoomByZone map[string]int `json:"room_by_zone"`
	// CurveByZoneHour is the hourly curve of the whole city, flattened: one entry
	// per zone per hour, keyed "<zone>/<hour>", every hour of every zone present.
	CurveByZoneHour map[string]int `json:"curve_by_zone_hour"`
}

// CurveKey is the key one place of the city's hourly curve is filed under.
func CurveKey(zoneID string, hour int) string {
	return fmt.Sprintf("%s/%02d", zoneID, hour)
}

// Run looks over every zone at once.
//
// The goroutines only report; the tallies are written here, on one goroutine.
func (s *Service) Run(operator string) (Round, error) {
	if operator == "" {
		return Round{}, errs.New(errs.CodeNoOperator, "sweep: say who is looking")
	}

	zones := s.store.ListZones()
	now := s.store.Now()

	found := make(chan Finding, len(zones))
	var wg sync.WaitGroup
	for _, zone := range zones {
		wg.Add(1)
		go func(zone model.Zone) {
			defer wg.Done()
			found <- s.look(zone, now)
		}(zone)
	}
	wg.Wait()
	close(found)

	round := Round{
		WaitingByZone:   map[string]int{},
		RoomByZone:      map[string]int{},
		CurveByZoneHour: map[string]int{},
	}
	for finding := range found {
		round.Zones = append(round.Zones, finding)
		round.WaitingByZone[finding.ZoneID] = finding.Waiting
		round.RoomByZone[finding.ZoneID] = finding.Room
		for hour, orders := range finding.Hours {
			round.CurveByZoneHour[CurveKey(finding.ZoneID, hour)] = orders
		}
		round.Waiting += finding.Waiting
		round.Late += finding.Late
		round.Room += finding.Room
		if finding.Short {
			round.ShortZones++
		}
	}

	byIndex := map[string]int{}
	for _, zone := range zones {
		byIndex[zone.ID] = zone.Index
	}
	sort.Slice(round.Zones, func(i, j int) bool {
		if byIndex[round.Zones[i].ZoneID] != byIndex[round.Zones[j].ZoneID] {
			return byIndex[round.Zones[i].ZoneID] < byIndex[round.Zones[j].ZoneID]
		}
		return round.Zones[i].ZoneID < round.Zones[j].ZoneID
	})
	return round, nil
}

// look works out one zone's figures.
func (s *Service) look(zone model.Zone, now time.Time) Finding {
	finding := Finding{ZoneID: zone.ID, Name: zone.Name}

	for _, shop := range s.store.ListShops(store.ShopFilter{ZoneID: zone.ID}) {
		finding.Shops++
		if shop.Taking() {
			finding.Taking++
		}
	}
	for _, rider := range s.store.ListRiders(store.RiderFilter{ZoneID: zone.ID}) {
		finding.Riders++
		if rider.OnDuty() {
			finding.OnDuty++
			finding.Room += rider.Room()
		}
	}

	for _, order := range s.store.ListOrders(store.OrderFilter{ZoneID: zone.ID}) {
		hour := order.PlacedAt.In(model.Beijing).Hour()
		if hour >= 0 && hour < HoursOfDay {
			finding.Hours[hour]++
		}
	}

	waiting := s.store.ListOrders(store.OrderFilter{ZoneID: zone.ID, Waiting: true})
	finding.Waiting = len(waiting)
	for _, order := range waiting {
		if order.Late(now) {
			finding.Late++
		}
	}
	if finding.Room > 0 {
		finding.Pressure = finding.Waiting * 100 / finding.Room
	} else if finding.Waiting > 0 {
		finding.Pressure = 100 * finding.Waiting
	}
	finding.Short = finding.Waiting > finding.Room
	return finding
}

// PeakHour is the hour the whole city took most orders in, read off the city's
// hourly curve, and how many it took then.
func (r Round) PeakHour() (hour int, orders int) {
	byHour := make([]int, HoursOfDay)
	for key, n := range r.CurveByZoneHour {
		at := strings.LastIndex(key, "/")
		if at < 0 {
			continue
		}
		h, err := strconv.Atoi(key[at+1:])
		if err != nil || h < 0 || h >= HoursOfDay {
			continue
		}
		byHour[h] += n
	}
	best, bestN := 0, -1
	for h, n := range byHour {
		if n > bestN {
			best, bestN = h, n
		}
	}
	if bestN < 0 {
		return 0, 0
	}
	return best, bestN
}

// CurvePlaces is how many places the city's hourly curve holds.
func (r Round) CurvePlaces() int {
	return len(r.CurveByZoneHour)
}

// Busiest hands back the zones with orders waiting, worst pressure first.
func (r Round) Busiest() []Finding {
	out := make([]Finding, 0, len(r.Zones))
	for _, finding := range r.Zones {
		if finding.Waiting == 0 {
			continue
		}
		out = append(out, finding)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Pressure != out[j].Pressure {
			return out[i].Pressure > out[j].Pressure
		}
		return out[i].ZoneID < out[j].ZoneID
	})
	return out
}

// Queue hands back the whole city's waiting queue, in the order it should be
// handed out.
func (s *Service) Queue() []queue.Entry {
	return queue.Of(s.store.ListOrders(store.OrderFilter{Waiting: true}), s.store.Now())
}
