// Package model holds the things a delivery board keeps track of.
//
// A city is cut into trading zones; shops sit in a zone and take time to cook;
// riders carry a few orders at a time along a route of stops; an order is placed
// at a shop, picked up, and dropped at an address in some zone.
package model

import (
	"fmt"
	"time"
)

// Beijing is the zone the board's books are kept in.
var Beijing = time.FixedZone("CST", 8*60*60)

// At builds an instant in the board's zone.
func At(year int, month time.Month, day, hour, minute int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, Beijing)
}

// Stamp renders an instant the way the books print it.
func Stamp(t time.Time) string {
	return t.In(Beijing).Format("2006-01-02 15:04")
}

// Clock renders just the time of day.
func Clock(t time.Time) string {
	return t.In(Beijing).Format("15:04")
}

// ParseStamp reads an instant out of text.
func ParseStamp(text string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse %q: %w", text, err)
	}
	return t, nil
}

// Board wide limits.
const (
	// MaxLoad is the most orders any rider may carry at once.
	MaxLoad = 5
	// MaxReachMetres is how far from a shop the board will still deliver.
	MaxReachMetres = 6000
	// PromiseMinutes is how long after placing an order the board promises it.
	PromiseMinutes = 45
	// StepMetres is the walking distance between two neighbouring zones.
	StepMetres = 1200
)

// Tier is how urgent an order is.
type Tier int

// The tiers, most urgent first.
const (
	// TierLate is an order that has already missed its promise.
	TierLate Tier = 0
	// TierPromised is an order that still has time on the clock.
	TierPromised Tier = 1
	// TierEasy is an order the customer asked to be brought later.
	TierEasy Tier = 2
)

// TierLabel prints a tier the way the console does.
func TierLabel(t Tier) string {
	switch t {
	case TierLate:
		return "已超时"
	case TierPromised:
		return "正常"
	case TierEasy:
		return "预约"
	default:
		return "未知"
	}
}

// Zone is one trading zone of the city.
type Zone struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Index is the zone's place along the ring road; neighbouring zones differ
	// by one.
	Index int `json:"index"`
	// Households is roughly how many homes the zone holds.
	Households int `json:"households"`
}

// MetresTo works out how far another zone is.
func (z Zone) MetresTo(other Zone) int {
	gap := z.Index - other.Index
	if gap < 0 {
		gap = -gap
	}
	return gap * StepMetres
}

// ShopState is whether a shop is taking orders.
type ShopState string

// The shop states.
const (
	ShopOpen    ShopState = "open"
	ShopBusy    ShopState = "busy"
	ShopClosed2 ShopState = "closed"
)

// ShopStateLabel prints a shop state.
func ShopStateLabel(s ShopState) string {
	switch s {
	case ShopOpen:
		return "营业中"
	case ShopBusy:
		return "出餐慢"
	case ShopClosed2:
		return "已休息"
	default:
		return "未知"
	}
}

// Shop is one restaurant on the board.
type Shop struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	ZoneID string    `json:"zone_id"`
	State  ShopState `json:"state"`
	// PrepMinutes is how long the shop takes to cook one order.
	PrepMinutes int `json:"prep_minutes"`
	// Orders is how many orders the shop has taken today.
	Orders int `json:"orders"`
}

// Taking reports whether the shop is taking new orders.
func (s Shop) Taking() bool {
	return s.State == ShopOpen || s.State == ShopBusy
}

// RiderState is what a rider is up to.
type RiderState string

// The rider states.
const (
	RiderIdle    RiderState = "idle"
	RiderRiding  RiderState = "riding"
	RiderResting RiderState = "resting"
	RiderOff     RiderState = "off"
)

// RiderStateLabel prints a rider state.
func RiderStateLabel(s RiderState) string {
	switch s {
	case RiderIdle:
		return "待接单"
	case RiderRiding:
		return "配送中"
	case RiderResting:
		return "休息中"
	case RiderOff:
		return "已下线"
	default:
		return "未知"
	}
}

// Rider is one courier on the board.
type Rider struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	ZoneID string     `json:"zone_id"`
	State  RiderState `json:"state"`
	// Load is how many orders the rider is carrying.
	Load int `json:"load"`
	// Cap is the most the rider will carry.
	Cap int `json:"cap"`
	// Delivered is how many orders the rider finished today.
	Delivered int `json:"delivered"`
	// Metres is how far the rider has ridden today.
	Metres int `json:"metres"`
}

// OnDuty reports whether the rider is on duty at all.
func (r Rider) OnDuty() bool {
	return r.State == RiderIdle || r.State == RiderRiding
}

// Room is how many more orders the rider will take.
func (r Rider) Room() int {
	limit := r.Cap
	if limit > MaxLoad {
		limit = MaxLoad
	}
	if room := limit - r.Load; room > 0 {
		return room
	}
	return 0
}

// OrderState is where an order has got to.
type OrderState string

// The order states.
const (
	OrderWaiting   OrderState = "waiting"
	OrderAssigned  OrderState = "assigned"
	OrderPickedUp  OrderState = "picked_up"
	OrderDelivered OrderState = "delivered"
	OrderCancelled OrderState = "cancelled"
)

// OrderStateLabel prints an order state.
func OrderStateLabel(s OrderState) string {
	switch s {
	case OrderWaiting:
		return "待派单"
	case OrderAssigned:
		return "已派单"
	case OrderPickedUp:
		return "已取餐"
	case OrderDelivered:
		return "已送达"
	case OrderCancelled:
		return "已取消"
	default:
		return "未知"
	}
}

// Order is one delivery on the board.
type Order struct {
	ID     string `json:"id"`
	ShopID string `json:"shop_id"`
	// ZoneID is where the food is going.
	ZoneID string `json:"zone_id"`
	// RiderID is who is carrying it, empty while it waits.
	RiderID string `json:"rider_id,omitempty"`
	// PlacedAt is when the customer placed it.
	PlacedAt time.Time `json:"placed_at"`
	// PromisedAt is when the board promised it.
	PromisedAt time.Time `json:"promised_at"`
	// DeliveredAt is when it actually landed, zero until then.
	DeliveredAt time.Time `json:"delivered_at,omitempty"`
	// FoodFen is what the food costs, in fen.
	FoodFen int `json:"food_fen"`
	// FeeFen is the delivery fee, in fen.
	FeeFen int        `json:"fee_fen"`
	State  OrderState `json:"state"`
	// Code is why it was refused or cancelled, empty otherwise.
	Code string `json:"code,omitempty"`
	// Asked marks an order the customer asked to have brought later.
	Asked bool `json:"asked,omitempty"`
}

// Open reports whether the order still needs work.
func (o Order) Open() bool {
	return o.State == OrderWaiting || o.State == OrderAssigned || o.State == OrderPickedUp
}

// Late reports whether the order has missed its promise by the given instant.
func (o Order) Late(now time.Time) bool {
	if o.State == OrderDelivered {
		return o.DeliveredAt.After(o.PromisedAt)
	}
	if o.State == OrderCancelled {
		return false
	}
	return now.After(o.PromisedAt)
}

// TierAt works out how urgent the order is at the given instant.
func (o Order) TierAt(now time.Time) Tier {
	switch {
	case o.Asked:
		return TierEasy
	case o.Late(now):
		return TierLate
	default:
		return TierPromised
	}
}

// TotalFen is what the customer pays altogether.
func (o Order) TotalFen() int {
	return o.FoodFen + o.FeeFen
}

// Yuan renders an amount in fen the way the console prints money.
func Yuan(fen int) string {
	sign := ""
	if fen < 0 {
		sign = "-"
		fen = -fen
	}
	return fmt.Sprintf("%s%d.%02d", sign, fen/100, fen%100)
}

// StopKind is what a rider does at a stop.
type StopKind string

// The stop kinds.
const (
	StopPickUp StopKind = "pick_up"
	StopDrop   StopKind = "drop"
)

// StopKindLabel prints a stop kind.
func StopKindLabel(k StopKind) string {
	switch k {
	case StopPickUp:
		return "取餐"
	case StopDrop:
		return "送达"
	default:
		return "未知"
	}
}

// Stop is one place a rider has to be.
type Stop struct {
	OrderID string   `json:"order_id"`
	Kind    StopKind `json:"kind"`
	ZoneID  string   `json:"zone_id"`
	// DueAt is when the rider should be there.
	DueAt time.Time `json:"due_at"`
}

// Label prints the stop the way the console does.
func (s Stop) Label() string {
	return fmt.Sprintf("%s %s@%s", s.OrderID, StopKindLabel(s.Kind), s.ZoneID)
}
