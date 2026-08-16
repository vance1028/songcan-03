// Package seed loads a demonstration board: one city at lunchtime.
package seed

import (
	"songcan/internal/errs"
	"songcan/internal/model"
	"songcan/internal/store"
)

// Orders is how many orders the demonstration board already holds.
const Orders = 18

// At is the instant the books are pinned to.
func At() (year int, month int, day int, hour int, minute int) {
	return 2026, 8, 16, 12, 30
}

// Load fills a store with the demonstration board.
func Load() (*store.Store, error) {
	st := store.New(model.At(2026, 8, 16, 12, 30))

	if err := loadZones(st); err != nil {
		return nil, err
	}
	if err := loadShops(st); err != nil {
		return nil, err
	}
	if err := loadRiders(st); err != nil {
		return nil, err
	}
	if err := loadOrders(st); err != nil {
		return nil, err
	}
	if err := loadRoutes(st); err != nil {
		return nil, err
	}
	st.SetNextOrder(Orders)
	return st, nil
}

func loadZones(st *store.Store) error {
	for _, zone := range []model.Zone{
		{ID: "Z-01", Name: "学府路", Index: 1, Households: 4200},
		{ID: "Z-02", Name: "梧桐里", Index: 2, Households: 3100},
		{ID: "Z-03", Name: "钟楼东", Index: 3, Households: 5400},
		{ID: "Z-04", Name: "河湾新区", Index: 4, Households: 2600},
		{ID: "Z-05", Name: "机场路", Index: 8, Households: 900},
	} {
		if err := st.PutZone(zone); err != nil {
			return err
		}
	}
	return nil
}

func loadShops(st *store.Store) error {
	for _, shop := range []model.Shop{
		{ID: "S-001", Name: "老陈砂锅", ZoneID: "Z-01", State: model.ShopOpen, PrepMinutes: 12, Orders: 2},
		{ID: "S-002", Name: "巷口拌面", ZoneID: "Z-01", State: model.ShopOpen, PrepMinutes: 8, Orders: 2},
		{ID: "S-003", Name: "梧桐轻食", ZoneID: "Z-02", State: model.ShopBusy, PrepMinutes: 22, Orders: 3},
		{ID: "S-004", Name: "钟楼卤味", ZoneID: "Z-03", State: model.ShopOpen, PrepMinutes: 15, Orders: 3},
		{ID: "S-005", Name: "三口小笼", ZoneID: "Z-03", State: model.ShopOpen, PrepMinutes: 10, Orders: 3},
		{ID: "S-006", Name: "河湾粥铺", ZoneID: "Z-04", State: model.ShopBusy, PrepMinutes: 18, Orders: 2},
		{ID: "S-007", Name: "夜航烧烤", ZoneID: "Z-05", State: model.ShopClosed2, PrepMinutes: 25, Orders: 1},
		{ID: "S-008", Name: "学府炸鸡", ZoneID: "Z-01", State: model.ShopOpen, PrepMinutes: 9, Orders: 1},
		// S-009 was entered in a hurry and never had a prep time put on it.
		{ID: "S-009", Name: "临时档口", ZoneID: "Z-04", State: model.ShopOpen, PrepMinutes: 0, Orders: 1},
	} {
		if err := st.PutShop(shop); err != nil {
			return err
		}
	}
	return nil
}

func loadRiders(st *store.Store) error {
	for _, rider := range []model.Rider{
		{ID: "R-01", Name: "赵晓", ZoneID: "Z-01", State: model.RiderRiding, Load: 1, Cap: 5, Delivered: 9, Metres: 14400},
		{ID: "R-02", Name: "钱明", ZoneID: "Z-02", State: model.RiderIdle, Load: 0, Cap: 4, Delivered: 6, Metres: 9600},
		{ID: "R-03", Name: "孙磊", ZoneID: "Z-03", State: model.RiderRiding, Load: 2, Cap: 2, Delivered: 11, Metres: 18000},
		{ID: "R-04", Name: "李芸", ZoneID: "Z-03", State: model.RiderIdle, Load: 0, Cap: 5, Delivered: 7, Metres: 12000},
		{ID: "R-05", Name: "周舟", ZoneID: "Z-04", State: model.RiderOff, Load: 0, Cap: 5, Delivered: 0, Metres: 0},
		{ID: "R-06", Name: "吴恒", ZoneID: "Z-05", State: model.RiderResting, Load: 0, Cap: 3, Delivered: 4, Metres: 7200},
	} {
		if err := st.PutRider(rider); err != nil {
			return err
		}
	}
	return nil
}

func loadOrders(st *store.Store) error {
	for _, order := range []model.Order{
		{
			ID: "O-0001", ShopID: "S-001", ZoneID: "Z-02", RiderID: "R-01",
			PlacedAt: model.At(2026, 8, 16, 11, 8), PromisedAt: model.At(2026, 8, 16, 11, 53),
			DeliveredAt: model.At(2026, 8, 16, 11, 46),
			FoodFen:     4200, FeeFen: 500, State: model.OrderDelivered,
		},
		{
			ID: "O-0002", ShopID: "S-002", ZoneID: "Z-01", RiderID: "R-01",
			PlacedAt: model.At(2026, 8, 16, 11, 20), PromisedAt: model.At(2026, 8, 16, 12, 5),
			DeliveredAt: model.At(2026, 8, 16, 12, 14),
			FoodFen:     2600, FeeFen: 300, State: model.OrderDelivered,
		},
		{
			ID: "O-0003", ShopID: "S-004", ZoneID: "Z-03", RiderID: "R-03",
			PlacedAt: model.At(2026, 8, 16, 11, 35), PromisedAt: model.At(2026, 8, 16, 12, 20),
			DeliveredAt: model.At(2026, 8, 16, 12, 3),
			FoodFen:     5800, FeeFen: 400, State: model.OrderDelivered,
		},
		{
			ID: "O-0004", ShopID: "S-005", ZoneID: "Z-04", RiderID: "R-03",
			PlacedAt: model.At(2026, 8, 16, 11, 41), PromisedAt: model.At(2026, 8, 16, 12, 26),
			DeliveredAt: model.At(2026, 8, 16, 12, 29),
			FoodFen:     3300, FeeFen: 600, State: model.OrderDelivered,
		},
		{
			ID: "O-0005", ShopID: "S-009", ZoneID: "Z-04", RiderID: "R-04",
			PlacedAt: model.At(2026, 8, 16, 11, 52), PromisedAt: model.At(2026, 8, 16, 12, 37),
			DeliveredAt: model.At(2026, 8, 16, 12, 21),
			FoodFen:     1900, FeeFen: 300, State: model.OrderDelivered,
		},
		{
			ID: "O-0006", ShopID: "S-003", ZoneID: "Z-02", RiderID: "R-01",
			PlacedAt: model.At(2026, 8, 16, 12, 2), PromisedAt: model.At(2026, 8, 16, 12, 47),
			FoodFen: 6400, FeeFen: 500, State: model.OrderPickedUp,
		},
		{
			ID: "O-0007", ShopID: "S-004", ZoneID: "Z-03", RiderID: "R-03",
			PlacedAt: model.At(2026, 8, 16, 12, 9), PromisedAt: model.At(2026, 8, 16, 12, 54),
			FoodFen: 2800, FeeFen: 300, State: model.OrderAssigned,
		},
		{
			ID: "O-0008", ShopID: "S-005", ZoneID: "Z-03", RiderID: "R-03",
			PlacedAt: model.At(2026, 8, 16, 12, 14), PromisedAt: model.At(2026, 8, 16, 12, 59),
			FoodFen: 4100, FeeFen: 400, State: model.OrderAssigned,
		},
		{
			ID: "O-0009", ShopID: "S-001", ZoneID: "Z-01",
			PlacedAt: model.At(2026, 8, 16, 11, 30), PromisedAt: model.At(2026, 8, 16, 12, 15),
			FoodFen: 3600, FeeFen: 400, State: model.OrderWaiting,
		},
		{
			ID: "O-0010", ShopID: "S-006", ZoneID: "Z-04",
			PlacedAt: model.At(2026, 8, 16, 11, 44), PromisedAt: model.At(2026, 8, 16, 12, 29),
			FoodFen: 2200, FeeFen: 500, State: model.OrderWaiting,
		},
		{
			ID: "O-0011", ShopID: "S-002", ZoneID: "Z-02",
			PlacedAt: model.At(2026, 8, 16, 12, 12), PromisedAt: model.At(2026, 8, 16, 12, 57),
			FoodFen: 1500, FeeFen: 300, State: model.OrderWaiting,
		},
		// The customer asked for this one to be brought later, and placed it early.
		{
			ID: "O-0012", ShopID: "S-005", ZoneID: "Z-03",
			PlacedAt: model.At(2026, 8, 16, 11, 5), PromisedAt: model.At(2026, 8, 16, 13, 3),
			FoodFen: 8800, FeeFen: 200, State: model.OrderWaiting, Asked: true,
		},
		{
			ID: "O-0013", ShopID: "S-004", ZoneID: "Z-03",
			PlacedAt: model.At(2026, 8, 16, 11, 15), PromisedAt: model.At(2026, 8, 16, 12, 0),
			FoodFen: 4700, FeeFen: 400, State: model.OrderWaiting,
		},
		// Placed earliest of all, and also asked for later.
		{
			ID: "O-0014", ShopID: "S-008", ZoneID: "Z-01",
			PlacedAt: model.At(2026, 8, 16, 10, 50), PromisedAt: model.At(2026, 8, 16, 13, 30),
			FoodFen: 5200, FeeFen: 300, State: model.OrderWaiting, Asked: true,
		},
		{
			ID: "O-0015", ShopID: "S-007", ZoneID: "Z-05",
			PlacedAt: model.At(2026, 8, 16, 12, 20), PromisedAt: model.At(2026, 8, 16, 13, 5),
			FoodFen: 3100, FeeFen: 400, State: model.OrderCancelled, Code: string(errs.CodeShopClosed),
		},
		{
			ID: "O-0016", ShopID: "S-003", ZoneID: "Z-02",
			PlacedAt: model.At(2026, 8, 16, 12, 22), PromisedAt: model.At(2026, 8, 16, 13, 7),
			FoodFen: 2400, FeeFen: 300, State: model.OrderCancelled, Code: string(errs.CodeShopClosed),
		},
		{
			ID: "O-0017", ShopID: "S-006", ZoneID: "Z-05",
			PlacedAt: model.At(2026, 8, 16, 12, 24), PromisedAt: model.At(2026, 8, 16, 13, 9),
			FoodFen: 2700, FeeFen: 900, State: model.OrderCancelled, Code: string(errs.CodeOutOfRange),
		},
		{
			ID: "O-0018", ShopID: "S-001", ZoneID: "Z-04",
			PlacedAt: model.At(2026, 8, 16, 12, 26), PromisedAt: model.At(2026, 8, 16, 13, 11),
			FoodFen: 1800, FeeFen: 500, State: model.OrderCancelled, Code: string(errs.CodeRiderOffline),
		},
	} {
		if err := st.PutOrder(order); err != nil {
			return err
		}
	}
	return nil
}

func loadRoutes(st *store.Store) error {
	routes := []struct {
		riderID string
		stops   []model.Stop
	}{
		{
			riderID: "R-01",
			stops: []model.Stop{
				{OrderID: "O-0006", Kind: model.StopPickUp, ZoneID: "Z-02", DueAt: model.At(2026, 8, 16, 12, 24)},
				{OrderID: "O-0006", Kind: model.StopDrop, ZoneID: "Z-02", DueAt: model.At(2026, 8, 16, 12, 47)},
			},
		},
		{
			riderID: "R-03",
			stops: []model.Stop{
				{OrderID: "O-0007", Kind: model.StopPickUp, ZoneID: "Z-03", DueAt: model.At(2026, 8, 16, 12, 24)},
				{OrderID: "O-0008", Kind: model.StopPickUp, ZoneID: "Z-03", DueAt: model.At(2026, 8, 16, 12, 24)},
				{OrderID: "O-0007", Kind: model.StopDrop, ZoneID: "Z-03", DueAt: model.At(2026, 8, 16, 12, 54)},
				{OrderID: "O-0008", Kind: model.StopDrop, ZoneID: "Z-03", DueAt: model.At(2026, 8, 16, 12, 59)},
			},
		},
	}
	for _, r := range routes {
		if err := st.PutRoute(r.riderID, r.stops); err != nil {
			return err
		}
	}
	return nil
}
