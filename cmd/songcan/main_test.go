package main

import (
	"bytes"
	"strings"
	"testing"
)

func output(t *testing.T, args ...string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := run(args, &buf); err != nil {
		t.Fatalf("songcan %s: %v", strings.Join(args, " "), err)
	}
	return buf.String()
}

func TestVersionAndHelp(t *testing.T) {
	if got := output(t, "version"); !strings.Contains(got, Version) {
		t.Errorf("version printed %q", got)
	}
	for _, args := range [][]string{{"help"}, {"-h"}, {"--help"}, {}} {
		got := output(t, args...)
		for _, want := range []string{"overview", "queue", "settle", "serve"} {
			if !strings.Contains(got, want) {
				t.Errorf("help does not mention %q", want)
			}
		}
	}
}

func TestUnknownSubcommand(t *testing.T) {
	var buf bytes.Buffer
	if err := run([]string{"nonsense"}, &buf); err == nil {
		t.Error("an unknown subcommand was accepted")
	}
}

func TestOverviewCommand(t *testing.T) {
	got := output(t, "overview")
	for _, want := range []string{
		"台账时刻 2026-08-16 12:30",
		"商圈 5 个，门店 9 家，营业 8 家，运力紧张商圈 1 个",
		"骑手 6 名，在岗 4 名，还能接 13 单",
		"订单 18 单，待派 6 单，在途 3 单，已送达 5 单，已取消 4 单",
		"在途超时 3 单，送达超时 2 单",
		"餐费 671.00 元，配送费 75.00 元",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the overview does not carry %q:\n%s", want, got)
		}
	}
}

func TestZonesCommand(t *testing.T) {
	got := output(t, "zones")
	for _, want := range []string{"Z-01", "学府路", "Z-05", "机场路", "4200"} {
		if !strings.Contains(got, want) {
			t.Errorf("the zones do not carry %q:\n%s", want, got)
		}
	}
}

func TestShopsCommand(t *testing.T) {
	got := output(t, "shops")
	for _, want := range []string{"S-001", "老陈砂锅", "S-009", "临时档口", "已休息"} {
		if !strings.Contains(got, want) {
			t.Errorf("the shops do not carry %q:\n%s", want, got)
		}
	}

	one := output(t, "shops", "-zone", "Z-01")
	if strings.Contains(one, "S-003") {
		t.Errorf("Z-01 alone still carries S-003:\n%s", one)
	}
	if !strings.Contains(one, "S-008") {
		t.Errorf("Z-01 alone is missing S-008:\n%s", one)
	}
}

func TestRidersCommand(t *testing.T) {
	got := output(t, "riders")
	for _, want := range []string{"R-01", "赵晓", "配送中", "R-03", "孙磊", "已下线"} {
		if !strings.Contains(got, want) {
			t.Errorf("the riders do not carry %q:\n%s", want, got)
		}
	}
}

func TestOrdersCommand(t *testing.T) {
	got := output(t, "orders")
	if !strings.Contains(got, "共 18 单") {
		t.Errorf("the orders do not say how many there are:\n%s", got)
	}
	for _, want := range []string{"O-0001", "O-0018", "已送达", "待派单", "已取消", "预约"} {
		if !strings.Contains(got, want) {
			t.Errorf("the orders do not carry %q:\n%s", want, got)
		}
	}

	waiting := output(t, "orders", "-state", "waiting")
	if !strings.Contains(waiting, "共 6 单") {
		t.Errorf("the waiting orders do not say 共 6 单:\n%s", waiting)
	}
}

func TestQueueCommand(t *testing.T) {
	got := output(t, "queue")
	for _, want := range []string{
		"待派 6 单：超时 3 单，正常 1 单，预约 2 单",
		"队列顺序 true，紧急度分段 true",
		"派单顺序 O-0013 > O-0009 > O-0010 > O-0011 > O-0014 > O-0012",
		"75 分钟",
		"100 分钟",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the queue does not carry %q:\n%s", want, got)
		}
	}
}

func TestLateCommand(t *testing.T) {
	got := output(t, "late")
	if !strings.Contains(got, "超时 5 单") {
		t.Errorf("the late list does not say 超时 5 单:\n%s", got)
	}
	for _, want := range []string{"O-0013", "O-0002", "O-0009", "O-0004", "O-0010"} {
		if !strings.Contains(got, want) {
			t.Errorf("the late list is missing %q:\n%s", want, got)
		}
	}
}

func TestRouteCommand(t *testing.T) {
	got := output(t, "route", "-rider", "R-03")
	for _, want := range []string{
		"站点 4 个，订单 2 单，顺序正确 true，重复站点 0 个，先取后送 true",
		"O-0007", "O-0008", "取餐", "送达",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("R-03's route does not carry %q:\n%s", want, got)
		}
	}

	var buf bytes.Buffer
	if err := run([]string{"route"}, &buf); err == nil {
		t.Error("a route with no rider was accepted")
	}
	if err := run([]string{"route", "-rider", "R-99"}, &buf); err == nil {
		t.Error("the route of a rider who is not on the books was handed over")
	}
}

func TestCityCommand(t *testing.T) {
	got := output(t, "city")
	for _, want := range []string{
		"全城待派 6 单，超时 3 单，余量 13 单，紧张商圈 1 个",
		"压力排序 Z-04(100%) > Z-01(50%) > Z-03(40%) > Z-02(25%)",
		"压力曲线 120 格，全天高峰 11 时 9 单",
		"Z-01", "Z-02", "Z-03", "Z-04", "Z-05",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the city sweep does not carry %q:\n%s", want, got)
		}
	}
}

func TestHoursCommand(t *testing.T) {
	got := output(t, "hours")
	for _, want := range []string{"10:00", "11:00", "12:00"} {
		if !strings.Contains(got, want) {
			t.Errorf("the hours do not carry %q:\n%s", want, got)
		}
	}
}

func TestCancelledCommand(t *testing.T) {
	got := output(t, "cancelled")
	for _, want := range []string{
		"SHOP_CLOSED", "OUT_OF_RANGE", "RIDER_OFFLINE", "取消原因 3 种",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the cancelled tally does not carry %q:\n%s", want, got)
		}
	}
	// The rows are named by the code, not by the whole sentence.
	if strings.Contains(got, "was taken off the board") {
		t.Errorf("the cancelled tally carries whole sentences:\n%s", got)
	}
}

func TestAssignCommand(t *testing.T) {
	got := output(t, "assign", "-order", "O-0009")
	for _, want := range []string{
		"O-0009 派给 R-01，取餐 11:42，送达 12:15，路线 4 站",
		"路线 O-0009 取餐@Z-01 > O-0009 送达@Z-01 > O-0006 取餐@Z-02 > O-0006 送达@Z-02",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("handing out O-0009 does not carry %q:\n%s", want, got)
		}
	}

	// With no order named, the head of the queue goes out.
	head := output(t, "assign")
	if !strings.Contains(head, "O-0013 派给 R-04") {
		t.Errorf("handing out the head of the queue gave:\n%s", head)
	}
}

func TestSweepCommand(t *testing.T) {
	got := output(t, "sweep", "-most", "3")
	for _, want := range []string{
		"候选 6 单，派出 3 单，仍待派 3 单",
		"O-0013", "O-0009", "O-0010",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the sweep does not carry %q:\n%s", want, got)
		}
	}
}

func TestSettleCommand(t *testing.T) {
	got := output(t, "settle")
	for _, want := range []string{
		"候选 5 单，结算 4 单，配送费 18.00 元，抽成 3.60 元，应付 22.40 元，罚款 4.00 元，超时 2 单",
		"账目平衡 true",
		"未结算 O-0005",
		"divide by zero",
		"O-0001", "O-0004",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the settlement does not carry %q:\n%s", want, got)
		}
	}
}

func TestSheetsCommand(t *testing.T) {
	got := output(t, "sheets")
	for _, want := range []string{"R-01", "10.40", "R-03", "12.00", "工资单 2 份"} {
		if !strings.Contains(got, want) {
			t.Errorf("the sheets do not carry %q:\n%s", want, got)
		}
	}
}

func TestNewAppLoadsTheDemonstrationBoard(t *testing.T) {
	var buf bytes.Buffer
	a, err := newApp(&buf)
	if err != nil {
		t.Fatalf("load the board: %v", err)
	}
	if got := len(a.store.ListZones()); got != 5 {
		t.Errorf("%d zone(s), want 5", got)
	}
}
