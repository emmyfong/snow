package eval

import (
	"errors"
	"fmt"
	"strings"

	"github.com/emmyfong/snow/pkg/api"
)

// ErrBudget is the cause of a refused trial launch.
var ErrBudget = errors.New("trial budget exhausted")

// BudgetError names the limit that stopped a launch, what it has counted,
// and what remains unknown.
type BudgetError struct {
	Limit    string
	Used     string
	InFlight int
	Unknown  bool
}

// Error explains why the launch was refused.
func (e *BudgetError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%v: %s used (%s)", ErrBudget, e.Limit, e.Used)
	if e.InFlight > 0 {
		fmt.Fprintf(&b, "; %d trial(s) in flight", e.InFlight)
	}
	if e.Unknown {
		b.WriteString("; some usage is unknown, so the remaining budget is a lower bound")
	}
	return b.String()
}

// Unwrap matches ErrBudget with errors.Is.
func (e *BudgetError) Unwrap() error { return ErrBudget }

// Budget limits how many trials run and how much observable usage they may
// spend. A zero limit is unbounded.
type Budget struct {
	MaxTrials int
	MaxTokens int
	MaxCost   float64
	Trials    int
	Tokens    int
	Cost      float64
	InFlight  int
	Unknown   bool
}

// Enabled reports whether any limit is set.
func (b Budget) Enabled() bool {
	return b.MaxTrials > 0 || b.MaxTokens > 0 || b.MaxCost > 0
}

// TryLaunch reserves one trial. It refuses a launch at a limit, and while
// the used amount is unknown.
func (b *Budget) TryLaunch() error {
	if b == nil {
		return nil
	}
	if b.MaxTrials > 0 && b.Trials >= b.MaxTrials {
		return &BudgetError{
			Limit:    fmt.Sprintf("%d trials", b.MaxTrials),
			Used:     fmt.Sprintf("%d launched", b.Trials),
			InFlight: b.InFlight,
			Unknown:  b.Unknown,
		}
	}
	if b.MaxTokens > 0 && (b.Unknown || b.Tokens >= b.MaxTokens) {
		return &BudgetError{
			Limit:    fmt.Sprintf("%d tokens", b.MaxTokens),
			Used:     fmt.Sprintf("%d counted", b.Tokens),
			InFlight: b.InFlight,
			Unknown:  b.Unknown,
		}
	}
	if b.MaxCost > 0 && (b.Unknown || b.Cost >= b.MaxCost) {
		return &BudgetError{
			Limit:    fmt.Sprintf("$%.2f", b.MaxCost),
			Used:     fmt.Sprintf("$%.2f estimated", b.Cost),
			InFlight: b.InFlight,
			Unknown:  b.Unknown,
		}
	}
	b.Trials++
	b.InFlight++
	return nil
}

// Finish releases one in-flight trial and records its observable usage. A
// trial with no price, or one the caller marks unknown, makes the remaining
// budget a lower bound.
func (b *Budget) Finish(u api.UsageTotals, unknown bool) {
	if b == nil {
		return
	}
	if b.InFlight > 0 {
		b.InFlight--
	}
	b.Tokens += u.Input + u.Output
	switch {
	case u.Priced:
		b.Cost += u.Cost
	case u.Input+u.Output > 0:
		b.Unknown = true
	}
	if unknown {
		b.Unknown = true
	}
}
