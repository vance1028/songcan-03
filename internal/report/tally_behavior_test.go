package report_test

import (
	"fmt"
	"strings"
	"testing"

	"songcan/internal/errs"
	"songcan/internal/report"
)

// rows renders a tally the way a reader compares it.
func rows(in []report.CodeRow) string {
	parts := make([]string, 0, len(in))
	for _, row := range in {
		parts = append(parts, fmt.Sprintf("%s=%d", row.Code, row.Count))
	}
	return strings.Join(parts, ",")
}

func TestCancelledTallyGroupsRefusalsOfTheSameKind(t *testing.T) {
	// Four refusals raised in four different places, two of them of the same
	// kind. The tally has three rows, not four.
	failures := []error{
		errs.New(errs.CodeShopClosed, "shop S-007 is 已休息"),
		errs.New(errs.CodeShopClosed, "shop S-003 is 已休息"),
		errs.New(errs.CodeOutOfRange, "shop S-006 is 4800 m from zone Z-05"),
		errs.New(errs.CodeRiderOffline, "rider R-05 is 已下线"),
	}

	got := report.Codes(failures)
	if want := "SHOP_CLOSED=2,OUT_OF_RANGE=1,RIDER_OFFLINE=1"; rows(got) != want {
		t.Errorf("the tally came out\n  %s\nwant\n  %s\ntwo refusals of the same kind belong in one row",
			rows(got), want)
	}
	if report.Kinds(got) != 3 {
		t.Errorf("the tally holds %d kind(s), want 3", report.Kinds(got))
	}
}

func TestCancelledTallyOfManyRefusalsOfOneKind(t *testing.T) {
	failures := make([]error, 0, 20)
	for i := 0; i < 20; i++ {
		failures = append(failures, errs.New(errs.CodeShopClosed, "shop S-%03d is 已休息", i+1))
	}

	got := report.Codes(failures)
	if want := "SHOP_CLOSED=20"; rows(got) != want {
		t.Errorf("the tally came out\n  %s\nwant\n  %s", rows(got), want)
	}
	if report.Kinds(got) != 1 {
		t.Errorf("twenty refusals of one kind came out as %d kind(s), want 1", report.Kinds(got))
	}
}

func TestCancelledTallyOfIdenticalSentences(t *testing.T) {
	// Two refusals with exactly the same code and exactly the same sentence, built
	// one after the other. They are two different failures, and they still belong
	// in one row.
	first := errs.New(errs.CodeRiderFull, "rider R-03 is carrying 2 order(s)")
	second := errs.New(errs.CodeRiderFull, "rider R-03 is carrying 2 order(s)")
	if first == second {
		t.Fatal("the two refusals came out as the very same failure")
	}

	got := report.Codes([]error{first, second})
	if want := "RIDER_FULL=2"; rows(got) != want {
		t.Errorf("the tally came out %s, want %s", rows(got), want)
	}
}

func TestCancelledTallyOfEveryCode(t *testing.T) {
	// Every code the board knows, twice each.
	failures := make([]error, 0)
	for _, code := range errs.Codes() {
		failures = append(failures, errs.New(code, "first"))
		failures = append(failures, errs.New(code, "second"))
	}

	got := report.Codes(failures)
	if len(got) != len(errs.Codes()) {
		t.Errorf("the tally holds %d row(s), want %d", len(got), len(errs.Codes()))
	}
	for _, row := range got {
		if row.Count != 2 {
			t.Errorf("%s came out %d time(s), want 2", row.Code, row.Count)
		}
		if !errs.Known(errs.Code(row.Code)) {
			t.Errorf("%q is not a code the board knows: the row name has to be the code",
				row.Code)
		}
	}
}

func TestCancelledTallyRowNamesAreCodes(t *testing.T) {
	// The row name is the code, not the whole sentence an operator reads.
	failures := []error{
		errs.New(errs.CodeShopClosed, "shop S-007 is 已休息 and will not cook this"),
		errs.New(errs.CodeShopClosed, "shop S-003 is 已休息 and will not cook this either"),
	}

	got := report.Codes(failures)
	if len(got) != 1 {
		t.Fatalf("the tally holds %d row(s), want 1: %s", len(got), rows(got))
	}
	if got[0].Code != string(errs.CodeShopClosed) {
		t.Errorf("the row is named %q, want %q", got[0].Code, errs.CodeShopClosed)
	}
	if strings.Contains(got[0].Code, "S-007") || strings.Contains(got[0].Code, "已休息") {
		t.Errorf("the row name %q carries the whole sentence rather than the code", got[0].Code)
	}
}

func TestCancelledTallyOfWrappedRefusals(t *testing.T) {
	// A refusal that was wrapped on its way up still tallies by its outermost
	// code.
	inner := errs.New(errs.CodeShopClosed, "shop S-007 is 已休息")
	failures := []error{
		errs.Wrap(errs.CodeBadRequest, inner, "place an order at S-007"),
		errs.Wrap(errs.CodeBadRequest, inner, "place an order at S-007 again"),
		inner,
	}

	got := report.Codes(failures)
	if want := "BAD_REQUEST=2,SHOP_CLOSED=1"; rows(got) != want {
		t.Errorf("the tally came out %s, want %s", rows(got), want)
	}
}

func TestCancelledTallyIsSortedWorstFirst(t *testing.T) {
	failures := []error{
		errs.New(errs.CodeRiderOffline, "one"),
		errs.New(errs.CodeShopClosed, "one"),
		errs.New(errs.CodeShopClosed, "two"),
		errs.New(errs.CodeShopClosed, "three"),
		errs.New(errs.CodeOutOfRange, "one"),
		errs.New(errs.CodeOutOfRange, "two"),
	}

	got := report.Codes(failures)
	if want := "SHOP_CLOSED=3,OUT_OF_RANGE=2,RIDER_OFFLINE=1"; rows(got) != want {
		t.Errorf("the tally came out %s, want %s", rows(got), want)
	}
	for i := 1; i < len(got); i++ {
		if got[i].Count > got[i-1].Count {
			t.Errorf("row %d has a higher count than the row above it: %s", i+1, rows(got))
		}
	}
}

func TestCancelledTallyTiesAreSortedByCode(t *testing.T) {
	failures := []error{
		errs.New(errs.CodeShopClosed, "one"),
		errs.New(errs.CodeRiderOffline, "one"),
		errs.New(errs.CodeOutOfRange, "one"),
	}

	got := report.Codes(failures)
	if want := "OUT_OF_RANGE=1,RIDER_OFFLINE=1,SHOP_CLOSED=1"; rows(got) != want {
		t.Errorf("the tally came out %s, want %s", rows(got), want)
	}
}

func TestCancelledTallyCountsAddUp(t *testing.T) {
	failures := make([]error, 0)
	for i := 0; i < 7; i++ {
		failures = append(failures, errs.New(errs.CodeShopClosed, "n %d", i))
	}
	for i := 0; i < 5; i++ {
		failures = append(failures, errs.New(errs.CodeOutOfRange, "n %d", i))
	}
	for i := 0; i < 3; i++ {
		failures = append(failures, errs.New(errs.CodeNoRider, "n %d", i))
	}

	got := report.Codes(failures)
	total := 0
	for _, row := range got {
		total += row.Count
	}
	if total != len(failures) {
		t.Errorf("the tally counts %d refusal(s), want %d", total, len(failures))
	}
	if report.Kinds(got) != 3 {
		t.Errorf("the tally holds %d kind(s), want 3", report.Kinds(got))
	}
}

func TestCancelledTallyOfTheDemonstrationBoard(t *testing.T) {
	service, err := loadedReport(t)
	if err != nil {
		t.Fatalf("load the board: %v", err)
	}

	got := service.Cancelled()
	if want := "SHOP_CLOSED=2,OUT_OF_RANGE=1,RIDER_OFFLINE=1"; rows(got) != want {
		t.Errorf("the cancelled tally came out\n  %s\nwant\n  %s", rows(got), want)
	}
	if report.Kinds(got) != 3 {
		t.Errorf("the board was cancelled for %d reason(s), want 3", report.Kinds(got))
	}
}

func TestCancelledTallySkipsNothings(t *testing.T) {
	got := report.Codes([]error{nil, errs.New(errs.CodeShopClosed, "one"), nil})
	if want := "SHOP_CLOSED=1"; rows(got) != want {
		t.Errorf("the tally came out %s, want %s", rows(got), want)
	}
	if empty := report.Codes(nil); len(empty) != 0 {
		t.Errorf("an empty batch gave %d row(s)", len(empty))
	}
	if report.Kinds(nil) != 0 {
		t.Errorf("an empty batch holds %d kind(s), want none", report.Kinds(nil))
	}
}
