package errs_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"songcan/internal/errs"
)

func TestAFaultCarriesItsCode(t *testing.T) {
	err := errs.New(errs.CodeShopClosed, "shop %s is %s", "S-007", "已休息")
	if got := errs.CodeOf(err); got != errs.CodeShopClosed {
		t.Errorf("the fault carries code %q, want %q", got, errs.CodeShopClosed)
	}
	if !errors.Is(err, errs.ShopClosed) {
		t.Error("the fault does not read as a closed shop")
	}
	if !strings.Contains(err.Error(), "S-007") {
		t.Errorf("the fault reads %q, want it to name the shop", err.Error())
	}
}

func TestAFaultIsNotItsSentinel(t *testing.T) {
	err := errs.New(errs.CodeShopClosed, "shop S-007 is 已休息")
	var target error = errs.ShopClosed
	if err == target {
		t.Error("a fault came out as the very sentinel it stands for")
	}
	if !errors.Is(err, target) {
		t.Error("the fault does not read as its sentinel")
	}
}

func TestWrapKeepsBothBranches(t *testing.T) {
	err := errs.Wrap(errs.CodeBadRequest, context.DeadlineExceeded, "look the board over")
	if !errors.Is(err, errs.BadRequest) {
		t.Error("the wrapped fault lost its own code")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Error("the wrapped fault lost the failure underneath it")
	}
	if branches := err.Unwrap(); len(branches) != 2 {
		t.Errorf("Unwrap handed back %d branch(es), want 2", len(branches))
	}
}

func TestWrapOfNothing(t *testing.T) {
	if err := errs.Wrap(errs.CodeBadRequest, nil, "nothing went wrong"); err != nil {
		t.Errorf("wrapping nothing gave %v", err)
	}
}

func TestDeepestReadsTheInnermostCode(t *testing.T) {
	inner := errs.New(errs.CodeRiderFull, "rider R-03 is carrying 2")
	middle := errs.Wrap(errs.CodeNoRider, inner, "no rider has room")
	outer := errs.Wrap(errs.CodeBadRequest, middle, "hand out O-0009")

	if got := errs.CodeOf(outer); got != errs.CodeBadRequest {
		t.Errorf("the outermost code is %q, want %q", got, errs.CodeBadRequest)
	}
	if got := errs.Deepest(outer); got != errs.CodeRiderFull {
		t.Errorf("the innermost code is %q, want %q", got, errs.CodeRiderFull)
	}
}

func TestChainThroughAnotherPackage(t *testing.T) {
	inner := errs.New(errs.CodeRiderFull, "rider R-03 is carrying 2")
	wrapped := fmt.Errorf("hand out O-0009: %w", inner)
	if !errors.Is(wrapped, errs.RiderFull) {
		t.Error("the chain through fmt.Errorf lost the code")
	}
	if got := errs.CodeOf(wrapped); got != errs.CodeRiderFull {
		t.Errorf("the code through fmt.Errorf is %q, want %q", got, errs.CodeRiderFull)
	}
}

func TestMissingAndWorthAnotherGo(t *testing.T) {
	for _, code := range []errs.Code{
		errs.CodeZoneNotFound, errs.CodeShopNotFound,
		errs.CodeRiderNotFound, errs.CodeOrderNotFound,
	} {
		if !errs.Missing(errs.New(code, "gone")) {
			t.Errorf("%s does not count as something missing", code)
		}
	}
	if errs.Missing(errs.New(errs.CodeShopClosed, "closed")) {
		t.Error("a closed shop counts as something missing")
	}

	for _, code := range []errs.Code{errs.CodeRiderFull, errs.CodeNoRider, errs.CodeRiderOffline} {
		if !errs.WorthAnotherGo(errs.New(code, "later")) {
			t.Errorf("%s is not worth another go", code)
		}
	}
	if errs.WorthAnotherGo(errs.New(errs.CodeOutOfRange, "too far")) {
		t.Error("an address out of range is worth another go")
	}
}

func TestMissingAndWorthAnotherGoThroughWrapping(t *testing.T) {
	inner := errs.New(errs.CodeRiderNotFound, "no rider R-09")
	wrapped := errs.Wrap(errs.CodeBadRequest, inner, "hand out O-0009")
	if !errs.Missing(wrapped) {
		t.Error("a wrapped missing rider does not count as something missing")
	}

	busy := errs.Wrap(errs.CodeBadRequest, errs.New(errs.CodeRiderFull, "full"), "hand out")
	if !errs.WorthAnotherGo(busy) {
		t.Error("a wrapped full rider is not worth another go")
	}
}

func TestKnownAndCodes(t *testing.T) {
	if !errs.Known(errs.CodeShopClosed) {
		t.Error("SHOP_CLOSED is not a code the board knows")
	}
	if errs.Known(errs.Code("NONSENSE")) {
		t.Error("NONSENSE is a code the board knows")
	}

	codes := errs.Codes()
	if len(codes) != 13 {
		t.Errorf("the board knows %d code(s), want 13", len(codes))
	}
	for i := 1; i < len(codes); i++ {
		if codes[i] < codes[i-1] {
			t.Errorf("the codes are not in order at %d: %s then %s", i, codes[i-1], codes[i])
		}
	}
	for _, code := range codes {
		if !errs.Known(code) {
			t.Errorf("%s came out of Codes but is not known", code)
		}
	}
}

func TestCodeOfSomethingElse(t *testing.T) {
	if got := errs.CodeOf(errors.New("something else")); got != errs.CodeBadRequest {
		t.Errorf("an unknown failure carries code %q, want %q", got, errs.CodeBadRequest)
	}
	if got := errs.CodeOf(nil); got != "" {
		t.Errorf("nothing carries code %q, want empty", got)
	}
	if got := errs.DetailOf(nil); got != "" {
		t.Errorf("nothing reads as %q, want empty", got)
	}
}

func TestDoesNotMatchTheWrongCode(t *testing.T) {
	err := errs.New(errs.CodeShopClosed, "shop S-007 is 已休息")
	if errors.Is(err, errs.RiderFull) {
		t.Error("a closed shop reads as a full rider")
	}
	if errors.Is(err, context.Canceled) {
		t.Error("a closed shop reads as a cancelled context")
	}
}

func TestErrorsAsReachesEveryLayer(t *testing.T) {
	inner := errs.New(errs.CodeRiderFull, "full")
	outer := errs.Wrap(errs.CodeNoRider, inner, "no rider")

	var fault *errs.Fault
	if !errors.As(outer, &fault) {
		t.Fatal("errors.As did not reach the outer fault")
	}
	if fault.Code != errs.CodeNoRider {
		t.Errorf("errors.As reached the fault with code %q, want %q", fault.Code, errs.CodeNoRider)
	}
}

func TestANilFaultReadsAsNothing(t *testing.T) {
	var fault *errs.Fault
	if got := fault.Error(); got != "" {
		t.Errorf("a fault that is not there reads as %q", got)
	}
	if branches := fault.Unwrap(); branches != nil {
		t.Errorf("a fault that is not there unwrapped to %v", branches)
	}
}
