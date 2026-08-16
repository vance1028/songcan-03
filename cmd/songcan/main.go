// Command songcan prints the delivery board and can put it behind HTTP.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"text/tabwriter"

	"songcan/internal/api"
	"songcan/internal/dispatch"
	"songcan/internal/errs"
	"songcan/internal/model"
	"songcan/internal/queue"
	"songcan/internal/report"
	"songcan/internal/seed"
	"songcan/internal/settle"
	"songcan/internal/store"
	"songcan/internal/sweep"
)

// Version is what the board calls itself.
const Version = "songcan 1.0.0"

// DefaultAddr is where serve listens unless told otherwise.
const DefaultAddr = "127.0.0.1:8820"

// Operator is who the command line books its work against.
const Operator = "console"

type app struct {
	store    *store.Store
	dispatch *dispatch.Service
	sweep    *sweep.Service
	settle   *settle.Service
	report   *report.Service
	out      io.Writer
}

func newApp(out io.Writer) (*app, error) {
	st, err := seed.Load()
	if err != nil {
		return nil, err
	}
	sweeps := sweep.New(st)
	settles := settle.New(st)
	return &app{
		store:    st,
		dispatch: dispatch.New(st),
		sweep:    sweeps,
		settle:   settles,
		report:   report.New(st, sweeps, settles),
		out:      out,
	}, nil
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "songcan: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		usage(out)
		return nil
	}

	switch args[0] {
	case "version":
		fmt.Fprintln(out, Version)
		return nil
	case "help", "-h", "--help":
		usage(out)
		return nil
	}

	a, err := newApp(out)
	if err != nil {
		return err
	}

	switch args[0] {
	case "overview":
		return a.overview()
	case "zones":
		return a.zones()
	case "shops":
		return a.shops(args[1:])
	case "riders":
		return a.riders(args[1:])
	case "orders":
		return a.orders(args[1:])
	case "queue":
		return a.queue()
	case "late":
		return a.late()
	case "route":
		return a.route(args[1:])
	case "city":
		return a.city()
	case "hours":
		return a.hours()
	case "cancelled":
		return a.cancelled()
	case "assign":
		return a.assign(args[1:])
	case "sweep":
		return a.runSweep(args[1:])
	case "settle":
		return a.settleDay()
	case "sheets":
		return a.sheets()
	case "serve":
		return a.serve(args[1:])
	default:
		return errs.New(errs.CodeBadRequest, "%q is not a subcommand; try help", args[0])
	}
}

func usage(out io.Writer) {
	fmt.Fprintln(out, Version)
	fmt.Fprintln(out, "用法: songcan <子命令> [参数]")
	for _, line := range []string{
		"  overview            一屏看完整个调度台",
		"  zones               商圈",
		"  shops [-zone Z]     门店",
		"  riders [-zone Z]    骑手",
		"  orders [-state S]   订单台账",
		"  queue               待派单队列",
		"  late                已超时的单",
		"  route -rider R      某个骑手的路线",
		"  city                各商圈运力巡检",
		"  hours               按小时汇总",
		"  cancelled           取消原因统计",
		"  assign -order O     把一单派给骑手",
		"  sweep [-most N]     按队列顺序连续派单",
		"  settle              当日结算",
		"  sheets              骑手工资单",
		"  serve [-addr A]     启动 HTTP 服务",
		"  version / help      版本与帮助",
	} {
		fmt.Fprintln(out, line)
	}
}

func (a *app) table() *tabwriter.Writer {
	return tabwriter.NewWriter(a.out, 0, 0, 2, ' ', 0)
}

func (a *app) overview() error {
	out, err := a.report.Overview()
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "台账时刻 %s\n", out.At)
	fmt.Fprintf(a.out, "商圈 %d 个，门店 %d 家，营业 %d 家，运力紧张商圈 %d 个\n",
		out.Zones, out.Shops, out.ShopsTaking, out.ShortZones)
	fmt.Fprintf(a.out, "骑手 %d 名，在岗 %d 名，还能接 %d 单\n",
		out.Riders, out.RidersOnDuty, out.Room)
	fmt.Fprintf(a.out, "订单 %d 单，待派 %d 单，在途 %d 单，已送达 %d 单，已取消 %d 单\n",
		out.Orders, out.Waiting, out.Riding, out.Delivered, out.Cancelled)
	fmt.Fprintf(a.out, "在途超时 %d 单，送达超时 %d 单\n", out.LateOpen, out.LateDelivered)
	fmt.Fprintf(a.out, "餐费 %s 元，配送费 %s 元\n",
		model.Yuan(out.FoodFen), model.Yuan(out.FeeFen))
	return nil
}

func (a *app) zones() error {
	w := a.table()
	fmt.Fprintln(w, "编号\t名称\t环序\t户数\t门店\t骑手\t订单\t待派\t配送费")
	for _, row := range a.report.Zones() {
		fmt.Fprintf(w, "%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%s\n",
			row.ZoneID, row.Name, row.Index, row.Households,
			row.Shops, row.Riders, row.Orders, row.Waiting, model.Yuan(row.FeeFen))
	}
	return w.Flush()
}

func (a *app) shops(args []string) error {
	fs := flag.NewFlagSet("shops", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	zone := fs.String("zone", "", "只看一个商圈")
	if err := fs.Parse(args); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "shops")
	}

	w := a.table()
	fmt.Fprintln(w, "编号\t名称\t商圈\t状态\t出餐分钟\t订单\t餐费\t超时")
	for _, row := range a.report.Shops() {
		if *zone != "" && row.ZoneID != *zone {
			continue
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\t%d\t%s\t%d\n",
			row.ShopID, row.Name, row.ZoneID, row.StateLabel,
			row.PrepMinutes, row.Orders, model.Yuan(row.FoodFen), row.Late)
	}
	return w.Flush()
}

func (a *app) riders(args []string) error {
	fs := flag.NewFlagSet("riders", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	zone := fs.String("zone", "", "只看一个商圈")
	if err := fs.Parse(args); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "riders")
	}

	w := a.table()
	fmt.Fprintln(w, "编号\t姓名\t商圈\t状态\t在手\t上限\t余量\t已送\t里程\t站点")
	for _, row := range a.report.Riders() {
		if *zone != "" && row.ZoneID != *zone {
			continue
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\n",
			row.RiderID, row.Name, row.ZoneID, row.StateLabel,
			row.Load, row.Cap, row.Room, row.Delivered, row.Metres, row.Stops)
	}
	return w.Flush()
}

func (a *app) orders(args []string) error {
	fs := flag.NewFlagSet("orders", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	state := fs.String("state", "", "只看一种状态")
	zone := fs.String("zone", "", "只看一个商圈")
	if err := fs.Parse(args); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "orders")
	}

	now := a.store.Now()
	orders := a.store.ListOrders(store.OrderFilter{
		State:  model.OrderState(*state),
		ZoneID: *zone,
	})

	w := a.table()
	fmt.Fprintln(w, "编号\t门店\t送达商圈\t骑手\t下单\t承诺\t餐费\t配送费\t状态\t紧急度")
	for _, order := range orders {
		rider := order.RiderID
		if rider == "" {
			rider = "-"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			order.ID, order.ShopID, order.ZoneID, rider,
			model.Clock(order.PlacedAt), model.Clock(order.PromisedAt),
			model.Yuan(order.FoodFen), model.Yuan(order.FeeFen),
			model.OrderStateLabel(order.State), model.TierLabel(order.TierAt(now)))
	}
	if err := w.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "共 %d 单\n", len(orders))
	return nil
}

func (a *app) printQueue(entries []queue.Entry) error {
	w := a.table()
	fmt.Fprintln(w, "编号\t门店\t送达商圈\t紧急度\t下单\t承诺\t已等\t合计")
	for _, entry := range entries {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%d 分钟\t%s\n",
			entry.OrderID, entry.ShopID, entry.ZoneID, entry.TierLabel,
			model.Clock(entry.PlacedAt), model.Clock(entry.PromisedAt),
			entry.WaitedMinutes, model.Yuan(entry.TotalFen))
	}
	return w.Flush()
}

func (a *app) queue() error {
	entries := a.sweep.Queue()
	if err := a.printQueue(entries); err != nil {
		return err
	}
	counts := queue.Counts(entries)
	fmt.Fprintf(a.out, "待派 %d 单：超时 %d 单，正常 %d 单，预约 %d 单\n",
		len(entries), counts[model.TierLate], counts[model.TierPromised], counts[model.TierEasy])
	fmt.Fprintf(a.out, "队列顺序 %v，紧急度分段 %v，派单顺序 %s\n",
		queue.Sorted(entries), queue.TiersGrouped(entries),
		strings.Join(queue.IDs(entries), " > "))
	return nil
}

func (a *app) late() error {
	entries := a.report.Late()
	if err := a.printQueue(entries); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "超时 %d 单\n", len(entries))
	return nil
}

func (a *app) route(args []string) error {
	fs := flag.NewFlagSet("route", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	rider := fs.String("rider", "", "骑手编号")
	if err := fs.Parse(args); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "route")
	}
	if *rider == "" {
		return errs.New(errs.CodeBadRequest, "route: 用 -rider 指定骑手")
	}

	held, err := a.dispatch.RouteOf(*rider)
	if err != nil {
		return err
	}

	w := a.table()
	fmt.Fprintln(w, "序\t订单\t动作\t商圈\t应到")
	for i, stop := range held.Stops {
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\n",
			i+1, stop.OrderID, model.StopKindLabel(stop.Kind), stop.ZoneID, model.Clock(stop.DueAt))
	}
	if err := w.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "站点 %d 个，订单 %d 单，顺序正确 %v，重复站点 %d 个，先取后送 %v\n",
		held.Len(), len(held.Orders()), held.InDueOrder(), held.Duplicates(), held.PickUpBeforeDrop())
	return nil
}

func (a *app) city() error {
	round, err := a.sweep.Run(Operator)
	if err != nil {
		return err
	}

	w := a.table()
	fmt.Fprintln(w, "商圈\t名称\t门店\t营业\t骑手\t在岗\t余量\t待派\t超时\t压力\t紧张")
	for _, finding := range round.Zones {
		short := "否"
		if finding.Short {
			short = "是"
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d%%\t%s\n",
			finding.ZoneID, finding.Name, finding.Shops, finding.Taking,
			finding.Riders, finding.OnDuty, finding.Room,
			finding.Waiting, finding.Late, finding.Pressure, short)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "全城待派 %d 单，超时 %d 单，余量 %d 单，紧张商圈 %d 个\n",
		round.Waiting, round.Late, round.Room, round.ShortZones)
	busiest := round.Busiest()
	names := make([]string, 0, len(busiest))
	for _, finding := range busiest {
		names = append(names, fmt.Sprintf("%s(%d%%)", finding.ZoneID, finding.Pressure))
	}
	fmt.Fprintf(a.out, "压力排序 %s\n", strings.Join(names, " > "))
	hour, orders := round.PeakHour()
	fmt.Fprintf(a.out, "压力曲线 %d 格，全天高峰 %02d 时 %d 单\n",
		round.CurvePlaces(), hour, orders)
	return nil
}

func (a *app) hours() error {
	w := a.table()
	fmt.Fprintln(w, "时段\t订单\t配送费\t超时")
	for _, row := range a.report.Hours() {
		fmt.Fprintf(w, "%s\t%d\t%s\t%d\n", row.Label, row.Orders, model.Yuan(row.FeeFen), row.Late)
	}
	return w.Flush()
}

func (a *app) cancelled() error {
	rows := a.report.Cancelled()
	w := a.table()
	fmt.Fprintln(w, "原因\t单数")
	for _, row := range rows {
		fmt.Fprintf(w, "%s\t%d\n", row.Code, row.Count)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "取消原因 %d 种\n", report.Kinds(rows))
	return nil
}

func (a *app) assign(args []string) error {
	fs := flag.NewFlagSet("assign", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	order := fs.String("order", "", "订单编号")
	if err := fs.Parse(args); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "assign")
	}

	orderID := *order
	if orderID == "" {
		entries := a.sweep.Queue()
		first, err := queue.First(entries)
		if err != nil {
			return err
		}
		orderID = first.OrderID
	}

	assignment, err := a.dispatch.Assign(orderID, Operator)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "%s 派给 %s，取餐 %s，送达 %s，路线 %d 站\n",
		assignment.OrderID, assignment.RiderID,
		model.Clock(assignment.PickUpAt), model.Clock(assignment.DropAt), assignment.Stops)
	fmt.Fprintf(a.out, "路线 %s\n", strings.Join(assignment.Route, " > "))
	return nil
}

func (a *app) runSweep(args []string) error {
	fs := flag.NewFlagSet("sweep", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	most := fs.Int("most", model.MaxLoad, "最多派几单")
	if err := fs.Parse(args); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "sweep")
	}

	round, err := a.dispatch.Sweep(Operator, *most)
	if err != nil {
		return err
	}

	w := a.table()
	fmt.Fprintln(w, "订单\t骑手\t取餐\t送达\t站点")
	for _, assignment := range round.Assignments {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\n",
			assignment.OrderID, assignment.RiderID,
			model.Clock(assignment.PickUpAt), model.Clock(assignment.DropAt), assignment.Stops)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "候选 %d 单，派出 %d 单，仍待派 %d 单\n", round.Asked, round.Handed, round.Left)
	if len(round.Refusals) > 0 {
		codes := make([]string, 0, len(round.Refusals))
		for code := range round.Refusals {
			codes = append(codes, code)
		}
		sortStrings(codes)
		parts := make([]string, 0, len(codes))
		for _, code := range codes {
			parts = append(parts, fmt.Sprintf("%s %d 单", code, round.Refusals[code]))
		}
		fmt.Fprintf(a.out, "未派出：%s\n", strings.Join(parts, "，"))
	}
	return nil
}

func sortStrings(in []string) {
	for i := 1; i < len(in); i++ {
		for j := i; j > 0 && in[j] < in[j-1]; j-- {
			in[j], in[j-1] = in[j-1], in[j]
		}
	}
}

func (a *app) settleDay() error {
	run, err := a.settle.Day(Operator)
	if err != nil {
		return err
	}

	w := a.table()
	fmt.Fprintln(w, "订单\t骑手\t门店\t配送费\t抽成\t罚款\t应付\t每分钟\t超时")
	for _, line := range run.Lines {
		late := "否"
		if line.Late {
			late = "是"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			line.OrderID, line.RiderID, line.ShopID,
			model.Yuan(line.FeeFen), model.Yuan(line.KeepFen), model.Yuan(line.FineFen),
			model.Yuan(line.PayFen), model.Yuan(line.PerMinuteFen), late)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "候选 %d 单，结算 %d 单，配送费 %s 元，抽成 %s 元，应付 %s 元，罚款 %s 元，超时 %d 单\n",
		run.Orders, run.Settled, model.Yuan(run.FeeFen), model.Yuan(run.KeepFen),
		model.Yuan(run.PayFen), model.Yuan(run.FineFen), run.LateOrders)
	fmt.Fprintf(a.out, "账目平衡 %v\n", settle.Balances(run))
	for _, refusal := range run.Refused {
		fmt.Fprintf(a.out, "未结算 %s：%s\n", refusal.OrderID, refusal.Detail)
	}
	return nil
}

func (a *app) sheets() error {
	sheets, err := a.settle.Sheets(Operator)
	if err != nil {
		return err
	}

	w := a.table()
	fmt.Fprintln(w, "骑手\t姓名\t单数\t应付\t罚款\t超时\t里程")
	for _, sheet := range sheets {
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\t%d\t%d\n",
			sheet.RiderID, sheet.Name, sheet.Orders,
			model.Yuan(sheet.PayFen), model.Yuan(sheet.FineFen), sheet.LateOrders, sheet.Metres)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "工资单 %d 份\n", len(sheets))
	return nil
}

func (a *app) serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	addr := fs.String("addr", DefaultAddr, "监听地址")
	if err := fs.Parse(args); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "serve")
	}

	logger := log.New(a.out, "songcan ", log.LstdFlags)
	fmt.Fprintf(a.out, "监听 %s\n", *addr)
	return api.Listen(*addr, api.Deps{
		Store:    a.store,
		Dispatch: a.dispatch,
		Sweep:    a.sweep,
		Settle:   a.settle,
		Report:   a.report,
		Logger:   logger,
	})
}
