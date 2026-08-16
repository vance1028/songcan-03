package api

import (
	"time"

	"songcan/internal/model"
	"songcan/internal/queue"
)

// zoneOut is how a zone is rendered.
type zoneOut struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Index      int    `json:"index"`
	Households int    `json:"households"`
}

func zoneView(zone model.Zone) zoneOut {
	return zoneOut{ID: zone.ID, Name: zone.Name, Index: zone.Index, Households: zone.Households}
}

func zoneViews(zones []model.Zone) []zoneOut {
	out := make([]zoneOut, 0, len(zones))
	for _, zone := range zones {
		out = append(out, zoneView(zone))
	}
	return out
}

// shopOut is how a shop is rendered.
type shopOut struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ZoneID      string `json:"zone_id"`
	State       string `json:"state"`
	StateLabel  string `json:"state_label"`
	PrepMinutes int    `json:"prep_minutes"`
	Orders      int    `json:"orders"`
	Taking      bool   `json:"taking"`
}

func shopView(shop model.Shop) shopOut {
	return shopOut{
		ID:          shop.ID,
		Name:        shop.Name,
		ZoneID:      shop.ZoneID,
		State:       string(shop.State),
		StateLabel:  model.ShopStateLabel(shop.State),
		PrepMinutes: shop.PrepMinutes,
		Orders:      shop.Orders,
		Taking:      shop.Taking(),
	}
}

func shopViews(shops []model.Shop) []shopOut {
	out := make([]shopOut, 0, len(shops))
	for _, shop := range shops {
		out = append(out, shopView(shop))
	}
	return out
}

// riderOut is how a rider is rendered.
type riderOut struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ZoneID     string `json:"zone_id"`
	State      string `json:"state"`
	StateLabel string `json:"state_label"`
	Load       int    `json:"load"`
	Cap        int    `json:"cap"`
	Room       int    `json:"room"`
	Delivered  int    `json:"delivered"`
	Metres     int    `json:"metres"`
	OnDuty     bool   `json:"on_duty"`
}

func riderView(rider model.Rider) riderOut {
	return riderOut{
		ID:         rider.ID,
		Name:       rider.Name,
		ZoneID:     rider.ZoneID,
		State:      string(rider.State),
		StateLabel: model.RiderStateLabel(rider.State),
		Load:       rider.Load,
		Cap:        rider.Cap,
		Room:       rider.Room(),
		Delivered:  rider.Delivered,
		Metres:     rider.Metres,
		OnDuty:     rider.OnDuty(),
	}
}

func riderViews(riders []model.Rider) []riderOut {
	out := make([]riderOut, 0, len(riders))
	for _, rider := range riders {
		out = append(out, riderView(rider))
	}
	return out
}

// orderOut is how an order is rendered.
type orderOut struct {
	ID          string `json:"id"`
	ShopID      string `json:"shop_id"`
	ZoneID      string `json:"zone_id"`
	RiderID     string `json:"rider_id,omitempty"`
	PlacedAt    string `json:"placed_at"`
	PromisedAt  string `json:"promised_at"`
	DeliveredAt string `json:"delivered_at,omitempty"`
	FoodFen     int    `json:"food_fen"`
	FeeFen      int    `json:"fee_fen"`
	TotalFen    int    `json:"total_fen"`
	State       string `json:"state"`
	StateLabel  string `json:"state_label"`
	Code        string `json:"code,omitempty"`
	Tier        int    `json:"tier"`
	TierLabel   string `json:"tier_label"`
	Late        bool   `json:"late"`
	Open        bool   `json:"open"`
	Asked       bool   `json:"asked,omitempty"`
}

func orderView(order model.Order, now time.Time) orderOut {
	tier := order.TierAt(now)
	out := orderOut{
		ID:         order.ID,
		ShopID:     order.ShopID,
		ZoneID:     order.ZoneID,
		RiderID:    order.RiderID,
		PlacedAt:   model.Stamp(order.PlacedAt),
		PromisedAt: model.Stamp(order.PromisedAt),
		FoodFen:    order.FoodFen,
		FeeFen:     order.FeeFen,
		TotalFen:   order.TotalFen(),
		State:      string(order.State),
		StateLabel: model.OrderStateLabel(order.State),
		Code:       order.Code,
		Tier:       int(tier),
		TierLabel:  model.TierLabel(tier),
		Late:       order.Late(now),
		Open:       order.Open(),
		Asked:      order.Asked,
	}
	if !order.DeliveredAt.IsZero() {
		out.DeliveredAt = model.Stamp(order.DeliveredAt)
	}
	return out
}

func orderViews(orders []model.Order, now time.Time) []orderOut {
	out := make([]orderOut, 0, len(orders))
	for _, order := range orders {
		out = append(out, orderView(order, now))
	}
	return out
}

// stopOut is how a stop is rendered.
type stopOut struct {
	OrderID   string `json:"order_id"`
	Kind      string `json:"kind"`
	KindLabel string `json:"kind_label"`
	ZoneID    string `json:"zone_id"`
	DueAt     string `json:"due_at"`
	Label     string `json:"label"`
}

func stopViews(stops []model.Stop) []stopOut {
	out := make([]stopOut, 0, len(stops))
	for _, stop := range stops {
		out = append(out, stopOut{
			OrderID:   stop.OrderID,
			Kind:      string(stop.Kind),
			KindLabel: model.StopKindLabel(stop.Kind),
			ZoneID:    stop.ZoneID,
			DueAt:     model.Stamp(stop.DueAt),
			Label:     stop.Label(),
		})
	}
	return out
}

// entryOut is how a queue entry is rendered.
type entryOut struct {
	OrderID       string `json:"order_id"`
	ShopID        string `json:"shop_id"`
	ZoneID        string `json:"zone_id"`
	Tier          int    `json:"tier"`
	TierLabel     string `json:"tier_label"`
	PlacedAt      string `json:"placed_at"`
	PromisedAt    string `json:"promised_at"`
	WaitedMinutes int    `json:"waited_minutes"`
	TotalFen      int    `json:"total_fen"`
}

func entryViews(entries []queue.Entry) []entryOut {
	out := make([]entryOut, 0, len(entries))
	for _, entry := range entries {
		out = append(out, entryOut{
			OrderID:       entry.OrderID,
			ShopID:        entry.ShopID,
			ZoneID:        entry.ZoneID,
			Tier:          int(entry.Tier),
			TierLabel:     entry.TierLabel,
			PlacedAt:      model.Stamp(entry.PlacedAt),
			PromisedAt:    model.Stamp(entry.PromisedAt),
			WaitedMinutes: entry.WaitedMinutes,
			TotalFen:      entry.TotalFen,
		})
	}
	return out
}
