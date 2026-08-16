// Package report sums the board up.
//
// Refusals are tallied by their code. A code is a small string, so two refusals of
// the same kind land in the same bucket however far apart they were raised. The
// failure values themselves are pointers to a fault, and two pointers are only
// equal when they are the very same allocation, so grouping by the failure instead
// of by its code puts every refusal in a bucket of its own.
package report

import (
	"sort"
	"time"

	"songcan/internal/errs"
	"songcan/internal/model"
	"songcan/internal/queue"
	"songcan/internal/settle"
	"songcan/internal/store"
	"songcan/internal/sweep"
)

// Service builds the reports.
type Service struct {
	store  *store.Store
	sweep  *sweep.Service
	settle *settle.Service
}

// New builds a report service.
func New(st *store.Store, sweeps *sweep.Service, settles *settle.Service) *Service {
	return &Service{store: st, sweep: sweeps, settle: settles}
}

// Overview is one screenful of the whole board.
type Overview struct {
	At string `json:"at"`
	// Zones is how many trading zones the city is cut into.
	Zones int `json:"zones"`
	// Shops is how many shops are on the books.
	Shops int `json:"shops"`
	// ShopsTaking is how many of them are taking orders.
	ShopsTaking int `json:"shops_taking"`
	// Riders is how many riders are on the books.
	Riders int `json:"riders"`
	// RidersOnDuty is how many of them are on duty.
	RidersOnDuty int `json:"riders_on_duty"`
	// Room is how many more orders the on duty riders will take.
	Room int `json:"room"`
	// Orders is how many orders are on the books.
	Orders int `json:"orders"`
	// Waiting is how many are waiting for a rider.
	Waiting int `json:"waiting"`
	// Riding is how many are with a rider.
	Riding int `json:"riding"`
	// Delivered is how many have landed.
	Delivered int `json:"delivered"`
	// Cancelled is how many were taken off the board.
	Cancelled int `json:"cancelled"`
	// LateOpen is how many open orders have already missed their promise.
	LateOpen int `json:"late_open"`
	// LateDelivered is how many landed after their promise.
	LateDelivered int `json:"late_delivered"`
	// FoodFen is what the food came to altogether.
	FoodFen int `json:"food_fen"`
	// FeeFen is the delivery fees altogether.
	FeeFen int `json:"fee_fen"`
	// ShortZones is how many zones are short of riders.
	ShortZones int `json:"short_zones"`
}

// Overview sums the board up.
func (s *Service) Overview() (Overview, error) {
	now := s.store.Now()
	out := Overview{At: model.Stamp(now)}

	out.Zones = len(s.store.ListZones())
	for _, shop := range s.store.ListShops(store.ShopFilter{}) {
		out.Shops++
		if shop.Taking() {
			out.ShopsTaking++
		}
	}
	for _, rider := range s.store.ListRiders(store.RiderFilter{}) {
		out.Riders++
		if rider.OnDuty() {
			out.RidersOnDuty++
			out.Room += rider.Room()
		}
	}
	for _, order := range s.store.ListOrders(store.OrderFilter{}) {
		out.Orders++
		out.FoodFen += order.FoodFen
		out.FeeFen += order.FeeFen
		switch order.State {
		case model.OrderWaiting:
			out.Waiting++
		case model.OrderAssigned, model.OrderPickedUp:
			out.Riding++
		case model.OrderDelivered:
			out.Delivered++
			if order.Late(now) {
				out.LateDelivered++
			}
		case model.OrderCancelled:
			out.Cancelled++
		}
		if order.Open() && order.Late(now) {
			out.LateOpen++
		}
	}

	round, err := s.sweep.Run("board")
	if err != nil {
		return Overview{}, err
	}
	out.ShortZones = round.ShortZones
	return out, nil
}

// ZoneRow is one zone's line in a report.
type ZoneRow struct {
	ZoneID     string `json:"zone_id"`
	Name       string `json:"name"`
	Index      int    `json:"index"`
	Households int    `json:"households"`
	Shops      int    `json:"shops"`
	Riders     int    `json:"riders"`
	Orders     int    `json:"orders"`
	Waiting    int    `json:"waiting"`
	FeeFen     int    `json:"fee_fen"`
}

// Zones lines the zones up.
func (s *Service) Zones() []ZoneRow {
	out := make([]ZoneRow, 0)
	for _, zone := range s.store.ListZones() {
		row := ZoneRow{
			ZoneID:     zone.ID,
			Name:       zone.Name,
			Index:      zone.Index,
			Households: zone.Households,
			Shops:      len(s.store.ListShops(store.ShopFilter{ZoneID: zone.ID})),
			Riders:     len(s.store.ListRiders(store.RiderFilter{ZoneID: zone.ID})),
		}
		for _, order := range s.store.ListOrders(store.OrderFilter{ZoneID: zone.ID}) {
			row.Orders++
			row.FeeFen += order.FeeFen
			if order.State == model.OrderWaiting {
				row.Waiting++
			}
		}
		out = append(out, row)
	}
	return out
}

// ShopRow is one shop's line in a report.
type ShopRow struct {
	ShopID      string `json:"shop_id"`
	Name        string `json:"name"`
	ZoneID      string `json:"zone_id"`
	State       string `json:"state"`
	StateLabel  string `json:"state_label"`
	PrepMinutes int    `json:"prep_minutes"`
	Orders      int    `json:"orders"`
	FoodFen     int    `json:"food_fen"`
	Late        int    `json:"late"`
}

// Shops lines the shops up.
func (s *Service) Shops() []ShopRow {
	now := s.store.Now()
	out := make([]ShopRow, 0)
	for _, shop := range s.store.ListShops(store.ShopFilter{}) {
		row := ShopRow{
			ShopID:      shop.ID,
			Name:        shop.Name,
			ZoneID:      shop.ZoneID,
			State:       string(shop.State),
			StateLabel:  model.ShopStateLabel(shop.State),
			PrepMinutes: shop.PrepMinutes,
		}
		for _, order := range s.store.ListOrders(store.OrderFilter{ShopID: shop.ID}) {
			row.Orders++
			row.FoodFen += order.FoodFen
			if order.Late(now) {
				row.Late++
			}
		}
		out = append(out, row)
	}
	return out
}

// RiderRow is one rider's line in a report.
type RiderRow struct {
	RiderID    string `json:"rider_id"`
	Name       string `json:"name"`
	ZoneID     string `json:"zone_id"`
	State      string `json:"state"`
	StateLabel string `json:"state_label"`
	Load       int    `json:"load"`
	Cap        int    `json:"cap"`
	Room       int    `json:"room"`
	Delivered  int    `json:"delivered"`
	Metres     int    `json:"metres"`
	Stops      int    `json:"stops"`
}

// Riders lines the riders up.
func (s *Service) Riders() []RiderRow {
	routes := s.store.Routes()
	out := make([]RiderRow, 0)
	for _, rider := range s.store.ListRiders(store.RiderFilter{}) {
		out = append(out, RiderRow{
			RiderID:    rider.ID,
			Name:       rider.Name,
			ZoneID:     rider.ZoneID,
			State:      string(rider.State),
			StateLabel: model.RiderStateLabel(rider.State),
			Load:       rider.Load,
			Cap:        rider.Cap,
			Room:       rider.Room(),
			Delivered:  rider.Delivered,
			Metres:     rider.Metres,
			Stops:      len(routes[rider.ID]),
		})
	}
	return out
}

// HourRow is one hour of the day.
type HourRow struct {
	Hour   int    `json:"hour"`
	Label  string `json:"label"`
	Orders int    `json:"orders"`
	FeeFen int    `json:"fee_fen"`
	Late   int    `json:"late"`
}

// Hours cuts the day into hours.
func (s *Service) Hours() []HourRow {
	now := s.store.Now()
	byHour := map[int]*HourRow{}
	for _, order := range s.store.ListOrders(store.OrderFilter{}) {
		hour := order.PlacedAt.In(model.Beijing).Hour()
		row, ok := byHour[hour]
		if !ok {
			row = &HourRow{Hour: hour, Label: padHour(hour) + ":00"}
			byHour[hour] = row
		}
		row.Orders++
		row.FeeFen += order.FeeFen
		if order.Late(now) {
			row.Late++
		}
	}
	out := make([]HourRow, 0, len(byHour))
	for _, row := range byHour {
		out = append(out, *row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Hour < out[j].Hour })
	return out
}

func padHour(hour int) string {
	if hour < 10 {
		return "0" + string(rune('0'+hour))
	}
	return string(rune('0'+hour/10)) + string(rune('0'+hour%10))
}

// CodeRow is how often one refusal code came up.
type CodeRow struct {
	Code  string `json:"code"`
	Count int    `json:"count"`
}

// Codes tallies the refusals a batch of failures carries.
//
// The bucket is the code, so refusals of the same kind land together whatever
// allocation raised them.
func Codes(failures []error) []CodeRow {
	byCode := map[errs.Code]int{}
	for _, err := range failures {
		if err == nil {
			continue
		}
		byCode[errs.CodeOf(err)]++
	}
	out := make([]CodeRow, 0, len(byCode))
	for code, count := range byCode {
		out = append(out, CodeRow{Code: string(code), Count: count})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Code < out[j].Code
	})
	return out
}

// Kinds is how many distinct refusal codes a batch holds.
func Kinds(rows []CodeRow) int {
	return len(rows)
}

// Cancelled tallies the codes the cancelled orders were taken off with.
func (s *Service) Cancelled() []CodeRow {
	failures := make([]error, 0)
	for _, order := range s.store.ListOrders(store.OrderFilter{State: model.OrderCancelled}) {
		if order.Code == "" {
			continue
		}
		failures = append(failures, errs.New(errs.Code(order.Code),
			"order %s was taken off the board", order.ID))
	}
	return Codes(failures)
}

// Queue hands back the city's waiting queue.
func (s *Service) Queue() []queue.Entry {
	return s.sweep.Queue()
}

// Late hands back every order that has missed its promise, worst first.
func (s *Service) Late() []queue.Entry {
	now := s.store.Now()
	late := make([]model.Order, 0)
	for _, order := range s.store.ListOrders(store.OrderFilter{}) {
		if order.State == model.OrderCancelled {
			continue
		}
		if order.Late(now) {
			late = append(late, order)
		}
	}
	return queue.Of(late, now)
}

// Window is what the board covers.
func (s *Service) Window() (time.Time, time.Time) {
	return s.settle.Window()
}
