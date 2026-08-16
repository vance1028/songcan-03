// Package settle works out what the riders are owed and what the platform keeps.
//
// The books are not always tidy: a shop that was entered with no prep time at all
// makes the per minute rate a division by zero, which panics. One bad order must
// not take the whole run down, so each order is worked out behind a guard that
// turns a panic into an ordinary refusal.
//
// A guard like that only works when recover is called by the deferred function
// itself. recover looks at the goroutine's state one frame up from where it is
// called: inside the deferred closure it sees the panicking frame and stops it,
// but from a helper the closure calls it is one frame too deep, sees nothing,
// returns nil, and the panic carries on unwinding.
package settle

import (
	"fmt"
	"sort"
	"time"

	"songcan/internal/errs"
	"songcan/internal/model"
	"songcan/internal/store"
)

// Rates the platform settles at.
const (
	// KeepPercent is the share of the delivery fee the platform keeps.
	KeepPercent = 20
	// LateFineFen is what a late delivery costs the rider.
	LateFineFen = 200
	// PerStopFen is what a rider is paid for each stop, on top of the fee.
	PerStopFen = 150
)

// Service settles the day.
type Service struct {
	store *store.Store
}

// New builds a settlement service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// Line is one order's settlement.
type Line struct {
	OrderID string `json:"order_id"`
	RiderID string `json:"rider_id"`
	ShopID  string `json:"shop_id"`
	// FoodFen is what the food cost.
	FoodFen int `json:"food_fen"`
	// FeeFen is the delivery fee the customer paid.
	FeeFen int `json:"fee_fen"`
	// KeepFen is the platform's share of the fee.
	KeepFen int `json:"keep_fen"`
	// PayFen is what the rider is owed for this order.
	PayFen int `json:"pay_fen"`
	// FineFen is what a late delivery cost the rider.
	FineFen int `json:"fine_fen"`
	// Late reports whether the order landed after its promise.
	Late bool `json:"late"`
	// PerMinuteFen is the fee divided by the shop's prep time.
	PerMinuteFen int `json:"per_minute_fen"`
}

// Refusal is one order the run could not settle.
type Refusal struct {
	OrderID string `json:"order_id"`
	Code    string `json:"code"`
	Detail  string `json:"detail"`
}

// Run is a whole day's settlement.
type Run struct {
	// Lines is every order that settled, ordered by identifier.
	Lines []Line `json:"lines"`
	// Refused is every order that could not be settled.
	Refused []Refusal `json:"refused"`
	// Orders is how many orders the run looked at.
	Orders int `json:"orders"`
	// Settled is how many of them settled.
	Settled int `json:"settled"`
	// FeeFen is the delivery fees altogether.
	FeeFen int `json:"fee_fen"`
	// KeepFen is what the platform keeps altogether.
	KeepFen int `json:"keep_fen"`
	// PayFen is what the riders are owed altogether.
	PayFen int `json:"pay_fen"`
	// FineFen is what late deliveries cost the riders altogether.
	FineFen int `json:"fine_fen"`
	// LateOrders is how many landed after their promise.
	LateOrders int `json:"late_orders"`
}

// lineOf works out one order's settlement.
//
// It panics on a shop with no prep time at all, which is what the guard in Run is
// there for.
func (s *Service) lineOf(order model.Order) (Line, error) {
	shop, err := s.store.Shop(order.ShopID)
	if err != nil {
		return Line{}, err
	}

	line := Line{
		OrderID: order.ID,
		RiderID: order.RiderID,
		ShopID:  order.ShopID,
		FoodFen: order.FoodFen,
		FeeFen:  order.FeeFen,
		Late:    order.DeliveredAt.After(order.PromisedAt),
	}
	line.KeepFen = order.FeeFen * KeepPercent / 100
	stops := 2
	line.PayFen = order.FeeFen - line.KeepFen + stops*PerStopFen
	if line.Late {
		line.FineFen = LateFineFen
		line.PayFen -= LateFineFen
	}
	// A shop with no prep time on the books divides by zero here.
	line.PerMinuteFen = order.FeeFen / shop.PrepMinutes
	return line, nil
}

// settleOne works out one order's settlement behind a guard.
//
// The recover sits in the deferred closure itself, which is the only place it can
// see the panicking frame; the named results are what the caller reads, so the
// closure writes to them.
func (s *Service) settleOne(order model.Order) (line Line, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			line = Line{}
			err = errs.New(errs.CodeBadRequest,
				"settle %s: the books are not fit to settle: %v", order.ID, rec)
		}
	}()
	return s.lineOf(order)
}

// Day settles every delivered order on the books.
func (s *Service) Day(operator string) (Run, error) {
	if operator == "" {
		return Run{}, errs.New(errs.CodeNoOperator, "settle: say who is settling")
	}

	orders := s.store.ListOrders(store.OrderFilter{State: model.OrderDelivered})
	run := Run{Orders: len(orders)}
	for _, order := range orders {
		line, err := s.settleOne(order)
		if err != nil {
			run.Refused = append(run.Refused, Refusal{
				OrderID: order.ID,
				Code:    string(errs.CodeOf(err)),
				Detail:  errs.DetailOf(err),
			})
			continue
		}
		run.Lines = append(run.Lines, line)
		run.Settled++
		run.FeeFen += line.FeeFen
		run.KeepFen += line.KeepFen
		run.PayFen += line.PayFen
		run.FineFen += line.FineFen
		if line.Late {
			run.LateOrders++
		}
	}
	sort.Slice(run.Lines, func(i, j int) bool { return run.Lines[i].OrderID < run.Lines[j].OrderID })
	sort.Slice(run.Refused, func(i, j int) bool { return run.Refused[i].OrderID < run.Refused[j].OrderID })
	return run, nil
}

// Sheet is one rider's pay.
type Sheet struct {
	RiderID string `json:"rider_id"`
	Name    string `json:"name"`
	// Orders is how many orders the rider settled.
	Orders int `json:"orders"`
	// PayFen is what the rider is owed.
	PayFen int `json:"pay_fen"`
	// FineFen is what late deliveries cost.
	FineFen int `json:"fine_fen"`
	// LateOrders is how many landed late.
	LateOrders int `json:"late_orders"`
	// Metres is how far the rider rode today.
	Metres int `json:"metres"`
}

// Sheets works out every rider's pay.
func (s *Service) Sheets(operator string) ([]Sheet, error) {
	run, err := s.Day(operator)
	if err != nil {
		return nil, err
	}

	byRider := map[string]*Sheet{}
	for _, line := range run.Lines {
		if line.RiderID == "" {
			continue
		}
		sheet, ok := byRider[line.RiderID]
		if !ok {
			rider, err := s.store.Rider(line.RiderID)
			if err != nil {
				return nil, err
			}
			sheet = &Sheet{RiderID: rider.ID, Name: rider.Name, Metres: rider.Metres}
			byRider[line.RiderID] = sheet
		}
		sheet.Orders++
		sheet.PayFen += line.PayFen
		sheet.FineFen += line.FineFen
		if line.Late {
			sheet.LateOrders++
		}
	}

	out := make([]Sheet, 0, len(byRider))
	for _, sheet := range byRider {
		out = append(out, *sheet)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RiderID < out[j].RiderID })
	return out, nil
}

// Print renders one line the way the console does.
func Print(line Line) string {
	return fmt.Sprintf("%s %s 配送费 %s 抽成 %s 应付 %s",
		line.OrderID, line.RiderID,
		model.Yuan(line.FeeFen), model.Yuan(line.KeepFen), model.Yuan(line.PayFen))
}

// Balances reports whether a run's money adds up.
func Balances(run Run) bool {
	fee, keep, pay, fine := 0, 0, 0, 0
	for _, line := range run.Lines {
		fee += line.FeeFen
		keep += line.KeepFen
		pay += line.PayFen
		fine += line.FineFen
	}
	return fee == run.FeeFen && keep == run.KeepFen && pay == run.PayFen && fine == run.FineFen
}

// Window is how long the settlement run covers.
func (s *Service) Window() (time.Time, time.Time) {
	now := s.store.Now()
	start := model.At(now.Year(), now.Month(), now.Day(), 0, 0)
	return start, now
}
