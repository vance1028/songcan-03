// Package dispatch hands waiting orders to riders.
package dispatch

import (
	"sort"
	"time"

	"songcan/internal/errs"
	"songcan/internal/model"
	"songcan/internal/queue"
	"songcan/internal/route"
	"songcan/internal/store"
)

// Service hands out the orders.
type Service struct {
	store *store.Store
}

// New builds a dispatch service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// Order is what a caller asks the board to take on.
type Order struct {
	ShopID   string `json:"shop_id"`
	ZoneID   string `json:"zone_id"`
	FoodFen  int    `json:"food_fen"`
	FeeFen   int    `json:"fee_fen"`
	Asked    bool   `json:"asked,omitempty"`
	Operator string `json:"operator,omitempty"`
}

// Place puts one order on the books.
func (s *Service) Place(ask Order) (model.Order, error) {
	if ask.FoodFen <= 0 {
		return model.Order{}, errs.New(errs.CodeBadRequest,
			"place: food worth %s", model.Yuan(ask.FoodFen))
	}
	if ask.FeeFen < 0 {
		return model.Order{}, errs.New(errs.CodeBadRequest,
			"place: a delivery fee of %s", model.Yuan(ask.FeeFen))
	}

	shop, err := s.store.Shop(ask.ShopID)
	if err != nil {
		return model.Order{}, err
	}
	if !shop.Taking() {
		return model.Order{}, errs.New(errs.CodeShopClosed,
			"shop %s is %s", shop.ID, model.ShopStateLabel(shop.State))
	}
	drop, err := s.store.Zone(ask.ZoneID)
	if err != nil {
		return model.Order{}, err
	}
	from, err := s.store.Zone(shop.ZoneID)
	if err != nil {
		return model.Order{}, err
	}
	if reach := from.MetresTo(drop); reach > model.MaxReachMetres {
		return model.Order{}, errs.New(errs.CodeOutOfRange,
			"shop %s is %d m from zone %s, the board reaches %d m",
			shop.ID, reach, drop.ID, model.MaxReachMetres)
	}

	now := s.store.Now()
	order := model.Order{
		ID:         s.store.NextOrderID(),
		ShopID:     shop.ID,
		ZoneID:     drop.ID,
		PlacedAt:   now,
		PromisedAt: now.Add(model.PromiseMinutes * time.Minute),
		FoodFen:    ask.FoodFen,
		FeeFen:     ask.FeeFen,
		State:      model.OrderWaiting,
		Asked:      ask.Asked,
	}
	if err := s.store.PutOrder(order); err != nil {
		return model.Order{}, err
	}

	shop.Orders++
	if err := s.store.PutShop(shop); err != nil {
		return model.Order{}, err
	}
	return order, nil
}

// Waiting hands back the queue of orders still waiting for a rider.
func (s *Service) Waiting() []queue.Entry {
	orders := s.store.ListOrders(store.OrderFilter{Waiting: true})
	return queue.Of(orders, s.store.Now())
}

// pick chooses the rider who should take an order.
//
// Riders on duty with room to spare, nearest to the shop first, then the one
// carrying least, then by identifier.
func (s *Service) pick(order model.Order) (model.Rider, error) {
	shop, err := s.store.Shop(order.ShopID)
	if err != nil {
		return model.Rider{}, err
	}
	from, err := s.store.Zone(shop.ZoneID)
	if err != nil {
		return model.Rider{}, err
	}

	zones := map[string]model.Zone{}
	for _, zone := range s.store.ListZones() {
		zones[zone.ID] = zone
	}

	riders := s.store.ListRiders(store.RiderFilter{OnDuty: true, HasRoom: true})
	if len(riders) == 0 {
		return model.Rider{}, errs.New(errs.CodeNoRider,
			"no rider on duty has room for order %s", order.ID)
	}
	sort.Slice(riders, func(i, j int) bool {
		left := from.MetresTo(zones[riders[i].ZoneID])
		right := from.MetresTo(zones[riders[j].ZoneID])
		if left != right {
			return left < right
		}
		if riders[i].Load != riders[j].Load {
			return riders[i].Load < riders[j].Load
		}
		return riders[i].ID < riders[j].ID
	})
	return riders[0], nil
}

// Assignment is what one handing out produced.
type Assignment struct {
	OrderID string `json:"order_id"`
	RiderID string `json:"rider_id"`
	// Stops is how many stops the rider's route holds afterwards.
	Stops int `json:"stops"`
	// PickUpAt is when the rider should collect the food.
	PickUpAt time.Time `json:"pick_up_at"`
	// DropAt is when the rider should hand it over.
	DropAt time.Time `json:"drop_at"`
	// Route prints the rider's whole route afterwards.
	Route []string `json:"route"`
}

// Assign hands one waiting order to a rider.
func (s *Service) Assign(orderID string, operator string) (Assignment, error) {
	if operator == "" {
		return Assignment{}, errs.New(errs.CodeNoOperator,
			"assign %s: say who is handing it out", orderID)
	}
	order, err := s.store.Order(orderID)
	if err != nil {
		return Assignment{}, err
	}
	if order.State != model.OrderWaiting {
		return Assignment{}, errs.New(errs.CodeAlreadyPlaced,
			"order %s is %s", order.ID, model.OrderStateLabel(order.State))
	}

	rider, err := s.pick(order)
	if err != nil {
		return Assignment{}, err
	}
	shop, err := s.store.Shop(order.ShopID)
	if err != nil {
		return Assignment{}, err
	}

	pickUpAt := order.PlacedAt.Add(time.Duration(shop.PrepMinutes) * time.Minute)
	dropAt := order.PromisedAt

	held, err := route.New(rider.ID, s.store.Route(rider.ID))
	if err != nil {
		return Assignment{}, err
	}
	withStops, err := held.InsertAll(
		model.Stop{OrderID: order.ID, Kind: model.StopPickUp, ZoneID: shop.ZoneID, DueAt: pickUpAt},
		model.Stop{OrderID: order.ID, Kind: model.StopDrop, ZoneID: order.ZoneID, DueAt: dropAt},
	)
	if err != nil {
		return Assignment{}, err
	}
	if err := s.store.PutRoute(rider.ID, withStops.Stops); err != nil {
		return Assignment{}, err
	}

	order.RiderID = rider.ID
	order.State = model.OrderAssigned
	if err := s.store.PutOrder(order); err != nil {
		return Assignment{}, err
	}

	rider.Load++
	rider.State = model.RiderRiding
	if err := s.store.PutRider(rider); err != nil {
		return Assignment{}, err
	}

	return Assignment{
		OrderID:  order.ID,
		RiderID:  rider.ID,
		Stops:    withStops.Len(),
		PickUpAt: pickUpAt,
		DropAt:   dropAt,
		Route:    withStops.Labels(),
	}, nil
}

// Round is what one pass over the queue produced.
type Round struct {
	// Asked is how many orders the round was asked to hand out.
	Asked int `json:"asked"`
	// Handed is how many it managed to hand out.
	Handed int `json:"handed"`
	// Left is how many are still waiting afterwards.
	Left int `json:"left"`
	// Assignments is what it handed out, in the order it did.
	Assignments []Assignment `json:"assignments"`
	// Refusals says why the rest were left, by code.
	Refusals map[string]int `json:"refusals,omitempty"`
}

// Sweep hands out as much of the queue as it can, taking it in queue order.
func (s *Service) Sweep(operator string, most int) (Round, error) {
	if operator == "" {
		return Round{}, errs.New(errs.CodeNoOperator, "sweep: say who is handing them out")
	}
	if most <= 0 {
		return Round{}, errs.New(errs.CodeBadRequest, "sweep: hand out %d order(s)", most)
	}

	entries := s.Waiting()
	round := Round{Asked: len(entries), Refusals: map[string]int{}}
	for _, entry := range entries {
		if round.Handed >= most {
			break
		}
		assignment, err := s.Assign(entry.OrderID, operator)
		if err != nil {
			round.Refusals[string(errs.CodeOf(err))]++
			continue
		}
		round.Assignments = append(round.Assignments, assignment)
		round.Handed++
	}
	round.Left = len(s.store.ListOrders(store.OrderFilter{Waiting: true}))
	if len(round.Refusals) == 0 {
		round.Refusals = nil
	}
	return round, nil
}

// PickUp marks an order as collected from the shop.
func (s *Service) PickUp(orderID string) (model.Order, error) {
	order, err := s.store.Order(orderID)
	if err != nil {
		return model.Order{}, err
	}
	if order.State != model.OrderAssigned {
		return model.Order{}, errs.New(errs.CodeAlreadyPlaced,
			"order %s is %s", order.ID, model.OrderStateLabel(order.State))
	}
	order.State = model.OrderPickedUp
	if err := s.store.PutOrder(order); err != nil {
		return model.Order{}, err
	}
	return order, nil
}

// Deliver marks an order as handed over.
func (s *Service) Deliver(orderID string) (model.Order, error) {
	order, err := s.store.Order(orderID)
	if err != nil {
		return model.Order{}, err
	}
	if order.State != model.OrderPickedUp && order.State != model.OrderAssigned {
		return model.Order{}, errs.New(errs.CodeAlreadySealed,
			"order %s is %s", order.ID, model.OrderStateLabel(order.State))
	}

	now := s.store.Now()
	order.State = model.OrderDelivered
	order.DeliveredAt = now
	if err := s.store.PutOrder(order); err != nil {
		return model.Order{}, err
	}

	if order.RiderID != "" {
		rider, err := s.store.Rider(order.RiderID)
		if err != nil {
			return model.Order{}, err
		}
		if rider.Load > 0 {
			rider.Load--
		}
		rider.Delivered++
		if rider.Load == 0 && rider.State == model.RiderRiding {
			rider.State = model.RiderIdle
		}
		if err := s.store.PutRider(rider); err != nil {
			return model.Order{}, err
		}

		held, err := route.New(rider.ID, s.store.Route(rider.ID))
		if err != nil {
			return model.Order{}, err
		}
		trimmed, err := held.Remove(order.ID)
		if err != nil {
			return model.Order{}, err
		}
		if err := s.store.PutRoute(rider.ID, trimmed.Stops); err != nil {
			return model.Order{}, err
		}
	}
	return order, nil
}

// Cancel takes an order off the board with a code.
func (s *Service) Cancel(orderID string, code errs.Code) (model.Order, error) {
	order, err := s.store.Order(orderID)
	if err != nil {
		return model.Order{}, err
	}
	if !order.Open() {
		return model.Order{}, errs.New(errs.CodeAlreadySealed,
			"order %s is %s", order.ID, model.OrderStateLabel(order.State))
	}
	if code == "" || !errs.Known(code) {
		return model.Order{}, errs.New(errs.CodeBadRequest,
			"cancel %s: %q is not a code the board knows", order.ID, code)
	}

	order.State = model.OrderCancelled
	order.Code = string(code)
	if err := s.store.PutOrder(order); err != nil {
		return model.Order{}, err
	}
	if order.RiderID != "" {
		rider, err := s.store.Rider(order.RiderID)
		if err != nil {
			return model.Order{}, err
		}
		if rider.Load > 0 {
			rider.Load--
		}
		if rider.Load == 0 && rider.State == model.RiderRiding {
			rider.State = model.RiderIdle
		}
		if err := s.store.PutRider(rider); err != nil {
			return model.Order{}, err
		}
		held, err := route.New(rider.ID, s.store.Route(rider.ID))
		if err != nil {
			return model.Order{}, err
		}
		trimmed, err := held.Remove(order.ID)
		if err != nil {
			return model.Order{}, err
		}
		if err := s.store.PutRoute(rider.ID, trimmed.Stops); err != nil {
			return model.Order{}, err
		}
	}
	return order, nil
}

// RouteOf hands back one rider's route.
func (s *Service) RouteOf(riderID string) (route.Route, error) {
	rider, err := s.store.Rider(riderID)
	if err != nil {
		return route.Route{}, err
	}
	return route.New(rider.ID, s.store.Route(rider.ID))
}
