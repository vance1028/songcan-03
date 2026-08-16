// Package store keeps the board's books in memory.
//
// Everything is handed out by value and sorted by identifier, so a caller can
// never reach in and change what is on the books by accident.
package store

import (
	"sort"
	"sync"
	"time"

	"songcan/internal/errs"
	"songcan/internal/model"
)

// Store holds the books.
type Store struct {
	mu     sync.RWMutex
	now    time.Time
	zones  map[string]model.Zone
	shops  map[string]model.Shop
	riders map[string]model.Rider
	orders map[string]model.Order
	routes map[string][]model.Stop
	nextID int
}

// New builds an empty store pinned to an instant.
func New(now time.Time) *Store {
	return &Store{
		now:    now,
		zones:  map[string]model.Zone{},
		shops:  map[string]model.Shop{},
		riders: map[string]model.Rider{},
		orders: map[string]model.Order{},
		routes: map[string][]model.Stop{},
	}
}

// Now is the instant the books are kept at.
func (s *Store) Now() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.now
}

// SetNow moves the books to another instant.
func (s *Store) SetNow(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = now
}

// NextOrderID hands out the next order identifier.
func (s *Store) NextOrderID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	return "O-" + pad(s.nextID)
}

// SetNextOrder tells the store how many order identifiers are already taken, so a
// freshly loaded board carries on from where its data left off.
func (s *Store) SetNextOrder(taken int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if taken > s.nextID {
		s.nextID = taken
	}
}

func pad(n int) string {
	digits := []byte("0000")
	for i := len(digits) - 1; i >= 0 && n > 0; i-- {
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return string(digits)
}

// PutZone writes a zone.
func (s *Store) PutZone(zone model.Zone) error {
	if zone.ID == "" {
		return errs.New(errs.CodeBadRequest, "put a zone with no identifier")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.zones[zone.ID] = zone
	return nil
}

// Zone reads one zone.
func (s *Store) Zone(id string) (model.Zone, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	zone, ok := s.zones[id]
	if !ok {
		return model.Zone{}, errs.New(errs.CodeZoneNotFound, "no zone %s on the books", id)
	}
	return zone, nil
}

// ListZones hands back every zone, ordered by their place on the ring road.
func (s *Store) ListZones() []model.Zone {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Zone, 0, len(s.zones))
	for _, zone := range s.zones {
		out = append(out, zone)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Index != out[j].Index {
			return out[i].Index < out[j].Index
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// PutShop writes a shop.
func (s *Store) PutShop(shop model.Shop) error {
	if shop.ID == "" {
		return errs.New(errs.CodeBadRequest, "put a shop with no identifier")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shops[shop.ID] = shop
	return nil
}

// Shop reads one shop.
func (s *Store) Shop(id string) (model.Shop, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	shop, ok := s.shops[id]
	if !ok {
		return model.Shop{}, errs.New(errs.CodeShopNotFound, "no shop %s on the books", id)
	}
	return shop, nil
}

// ShopFilter narrows a shop listing.
type ShopFilter struct {
	ZoneID string
	State  model.ShopState
	Taking bool
}

// ListShops hands back the shops that match, ordered by identifier.
func (s *Store) ListShops(filter ShopFilter) []model.Shop {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Shop, 0, len(s.shops))
	for _, shop := range s.shops {
		if filter.ZoneID != "" && shop.ZoneID != filter.ZoneID {
			continue
		}
		if filter.State != "" && shop.State != filter.State {
			continue
		}
		if filter.Taking && !shop.Taking() {
			continue
		}
		out = append(out, shop)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// PutRider writes a rider.
func (s *Store) PutRider(rider model.Rider) error {
	if rider.ID == "" {
		return errs.New(errs.CodeBadRequest, "put a rider with no identifier")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.riders[rider.ID] = rider
	return nil
}

// Rider reads one rider.
func (s *Store) Rider(id string) (model.Rider, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rider, ok := s.riders[id]
	if !ok {
		return model.Rider{}, errs.New(errs.CodeRiderNotFound, "no rider %s on the books", id)
	}
	return rider, nil
}

// RiderFilter narrows a rider listing.
type RiderFilter struct {
	ZoneID  string
	State   model.RiderState
	OnDuty  bool
	HasRoom bool
}

// ListRiders hands back the riders that match, ordered by identifier.
func (s *Store) ListRiders(filter RiderFilter) []model.Rider {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Rider, 0, len(s.riders))
	for _, rider := range s.riders {
		if filter.ZoneID != "" && rider.ZoneID != filter.ZoneID {
			continue
		}
		if filter.State != "" && rider.State != filter.State {
			continue
		}
		if filter.OnDuty && !rider.OnDuty() {
			continue
		}
		if filter.HasRoom && rider.Room() == 0 {
			continue
		}
		out = append(out, rider)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// PutOrder writes an order.
func (s *Store) PutOrder(order model.Order) error {
	if order.ID == "" {
		return errs.New(errs.CodeBadRequest, "put an order with no identifier")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orders[order.ID] = order
	return nil
}

// Order reads one order.
func (s *Store) Order(id string) (model.Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	order, ok := s.orders[id]
	if !ok {
		return model.Order{}, errs.New(errs.CodeOrderNotFound, "no order %s on the books", id)
	}
	return order, nil
}

// OrderFilter narrows an order listing.
type OrderFilter struct {
	ShopID  string
	ZoneID  string
	RiderID string
	State   model.OrderState
	Open    bool
	Waiting bool
}

// ListOrders hands back the orders that match, ordered by identifier.
func (s *Store) ListOrders(filter OrderFilter) []model.Order {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Order, 0, len(s.orders))
	for _, order := range s.orders {
		if filter.ShopID != "" && order.ShopID != filter.ShopID {
			continue
		}
		if filter.ZoneID != "" && order.ZoneID != filter.ZoneID {
			continue
		}
		if filter.RiderID != "" && order.RiderID != filter.RiderID {
			continue
		}
		if filter.State != "" && order.State != filter.State {
			continue
		}
		if filter.Open && !order.Open() {
			continue
		}
		if filter.Waiting && order.State != model.OrderWaiting {
			continue
		}
		out = append(out, order)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// PutRoute writes a rider's route.
//
// The stops are copied on the way in, so the caller's slice and the one on the
// books never share a backing array.
func (s *Store) PutRoute(riderID string, stops []model.Stop) error {
	if riderID == "" {
		return errs.New(errs.CodeBadRequest, "put a route with no rider")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := make([]model.Stop, len(stops))
	copy(kept, stops)
	s.routes[riderID] = kept
	return nil
}

// Route reads a rider's route.
//
// The stops are copied on the way out for the same reason.
func (s *Store) Route(riderID string) []model.Stop {
	s.mu.RLock()
	defer s.mu.RUnlock()
	stops := s.routes[riderID]
	out := make([]model.Stop, len(stops))
	copy(out, stops)
	return out
}

// Routes hands back every rider's route.
func (s *Store) Routes() map[string][]model.Stop {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string][]model.Stop, len(s.routes))
	for riderID, stops := range s.routes {
		kept := make([]model.Stop, len(stops))
		copy(kept, stops)
		out[riderID] = kept
	}
	return out
}
