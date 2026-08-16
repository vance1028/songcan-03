// Package errs carries the codes a delivery board refuses work with.
package errs

import (
	"errors"
	"fmt"
	"sort"
)

// Code names a kind of failure.
type Code string

// The codes the board uses.
const (
	CodeBadRequest    Code = "BAD_REQUEST"
	CodeZoneNotFound  Code = "ZONE_NOT_FOUND"
	CodeShopNotFound  Code = "SHOP_NOT_FOUND"
	CodeRiderNotFound Code = "RIDER_NOT_FOUND"
	CodeOrderNotFound Code = "ORDER_NOT_FOUND"
	CodeShopClosed    Code = "SHOP_CLOSED"
	CodeRiderOffline  Code = "RIDER_OFFLINE"
	CodeRiderFull     Code = "RIDER_FULL"
	CodeOutOfRange    Code = "OUT_OF_RANGE"
	CodeAlreadyPlaced Code = "ALREADY_PLACED"
	CodeAlreadySealed Code = "ALREADY_SEALED"
	CodeNoRider       Code = "NO_RIDER"
	CodeNoOperator    Code = "NO_OPERATOR"
)

// The sentinel that stands for each code.
var (
	BadRequest    = errors.New(string(CodeBadRequest))
	ZoneNotFound  = errors.New(string(CodeZoneNotFound))
	ShopNotFound  = errors.New(string(CodeShopNotFound))
	RiderNotFound = errors.New(string(CodeRiderNotFound))
	OrderNotFound = errors.New(string(CodeOrderNotFound))
	ShopClosed    = errors.New(string(CodeShopClosed))
	RiderOffline  = errors.New(string(CodeRiderOffline))
	RiderFull     = errors.New(string(CodeRiderFull))
	OutOfRange    = errors.New(string(CodeOutOfRange))
	AlreadyPlaced = errors.New(string(CodeAlreadyPlaced))
	AlreadySealed = errors.New(string(CodeAlreadySealed))
	NoRider       = errors.New(string(CodeNoRider))
	NoOperator    = errors.New(string(CodeNoOperator))
)

var sentinels = map[Code]error{
	CodeBadRequest:    BadRequest,
	CodeZoneNotFound:  ZoneNotFound,
	CodeShopNotFound:  ShopNotFound,
	CodeRiderNotFound: RiderNotFound,
	CodeOrderNotFound: OrderNotFound,
	CodeShopClosed:    ShopClosed,
	CodeRiderOffline:  RiderOffline,
	CodeRiderFull:     RiderFull,
	CodeOutOfRange:    OutOfRange,
	CodeAlreadyPlaced: AlreadyPlaced,
	CodeAlreadySealed: AlreadySealed,
	CodeNoRider:       NoRider,
	CodeNoOperator:    NoOperator,
}

// Fault is one refusal, carrying the code that names it and the failure it was
// built on top of.
type Fault struct {
	Code   Code
	Detail string
	cause  error
}

// New builds a fault with a code and a sentence.
func New(code Code, format string, args ...any) *Fault {
	return &Fault{Code: code, Detail: fmt.Sprintf(format, args...)}
}

// Wrap builds a fault on top of another failure.
func Wrap(code Code, cause error, format string, args ...any) *Fault {
	if cause == nil {
		return nil
	}
	return &Fault{Code: code, Detail: fmt.Sprintf(format, args...), cause: cause}
}

// Error renders the fault the way an operator reads it.
func (f *Fault) Error() string {
	if f == nil {
		return ""
	}
	if f.cause != nil {
		return fmt.Sprintf("%s: %s: %v", f.Code, f.Detail, f.cause)
	}
	return fmt.Sprintf("%s: %s", f.Code, f.Detail)
}

// Unwrap hands back both branches: the sentinel that names the code and the
// failure underneath.
func (f *Fault) Unwrap() []error {
	if f == nil {
		return nil
	}
	out := make([]error, 0, 2)
	if kind := sentinels[f.Code]; kind != nil {
		out = append(out, kind)
	}
	if f.cause != nil {
		out = append(out, f.cause)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// CodeOf reads the code off the outermost fault in a chain.
func CodeOf(err error) Code {
	var fault *Fault
	if errors.As(err, &fault) {
		return fault.Code
	}
	if err != nil {
		return CodeBadRequest
	}
	return ""
}

// DetailOf reads the sentence an operator reads.
func DetailOf(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// Deepest reads the code off the innermost fault in a chain.
func Deepest(err error) Code {
	last := Code("")
	for err != nil {
		var fault *Fault
		if !errors.As(err, &fault) {
			break
		}
		last = fault.Code
		err = fault.cause
	}
	return last
}

// Missing reports whether a failure says something was not on the books.
func Missing(err error) bool {
	for _, kind := range []error{ZoneNotFound, ShopNotFound, RiderNotFound, OrderNotFound} {
		if errors.Is(err, kind) {
			return true
		}
	}
	return false
}

// WorthAnotherGo reports whether a failure is worth trying again later.
func WorthAnotherGo(err error) bool {
	for _, kind := range []error{RiderFull, NoRider, RiderOffline} {
		if errors.Is(err, kind) {
			return true
		}
	}
	return false
}

// Known reports whether a code is one of ours.
func Known(code Code) bool {
	_, ok := sentinels[code]
	return ok
}

// Codes hands back every code the board knows, in order.
func Codes() []Code {
	out := make([]Code, 0, len(sentinels))
	for code := range sentinels {
		out = append(out, code)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
