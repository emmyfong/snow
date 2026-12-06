package eval

import (
	"errors"
	"strings"
	"testing"

	"github.com/emmyfong/snow/pkg/api"
)

// TestTrialBudgetStopsLaunch prevents new trials at the threshold and
// reports unknown or in-flight consumption.
func TestTrialBudgetStopsLaunch(t *testing.T) {
	t.Run("trial limit", func(t *testing.T) {
		b := &Budget{MaxTrials: 2}
		for i := 0; i < 2; i++ {
			if err := b.TryLaunch(); err != nil {
				t.Fatalf("launch %d: %v", i+1, err)
			}
		}
		err := b.TryLaunch()
		if !errors.Is(err, ErrBudget) {
			t.Fatalf("error %v; want ErrBudget", err)
		}
		var be *BudgetError
		if !errors.As(err, &be) {
			t.Fatalf("error %T; want *BudgetError", err)
		}
		if be.InFlight != 2 {
			t.Fatalf("in flight %d; want 2", be.InFlight)
		}
		b.Finish(api.UsageTotals{Input: 100, Output: 10}, false)
		if b.InFlight != 1 {
			t.Fatalf("in flight %d after finish; want 1", b.InFlight)
		}
	})

	t.Run("token limit", func(t *testing.T) {
		b := &Budget{MaxTokens: 100}
		if err := b.TryLaunch(); err != nil {
			t.Fatal(err)
		}
		b.Finish(api.UsageTotals{Input: 80, Output: 30}, false)
		err := b.TryLaunch()
		if !errors.Is(err, ErrBudget) {
			t.Fatalf("error %v; want ErrBudget", err)
		}
		if !strings.Contains(err.Error(), "110 counted") {
			t.Fatalf("error %q; want the counted tokens", err)
		}
	})

	t.Run("cost limit", func(t *testing.T) {
		b := &Budget{MaxCost: 0.05}
		if err := b.TryLaunch(); err != nil {
			t.Fatal(err)
		}
		b.Finish(api.UsageTotals{Input: 10, Output: 1, Cost: 0.05, Priced: true}, false)
		err := b.TryLaunch()
		if !errors.Is(err, ErrBudget) {
			t.Fatalf("error %v; want ErrBudget", err)
		}
		if !strings.Contains(err.Error(), "$0.05") {
			t.Fatalf("error %q; want the cost limit", err)
		}
	})

	t.Run("unknown usage", func(t *testing.T) {
		b := &Budget{MaxTokens: 1000}
		if err := b.TryLaunch(); err != nil {
			t.Fatal(err)
		}
		b.Finish(api.UsageTotals{Input: 10, Output: 1}, false)
		err := b.TryLaunch()
		if !errors.Is(err, ErrBudget) {
			t.Fatalf("error %v; want ErrBudget", err)
		}
		var be *BudgetError
		if !errors.As(err, &be) || !be.Unknown {
			t.Fatalf("error %#v; want an unknown-usage warning", be)
		}
		if !strings.Contains(err.Error(), "lower bound") {
			t.Fatalf("error %q; want the lower-bound warning", err)
		}
	})

	t.Run("nil budget", func(t *testing.T) {
		var b *Budget
		if err := b.TryLaunch(); err != nil {
			t.Fatalf("nil budget refused: %v", err)
		}
		b.Finish(api.UsageTotals{Input: 1, Output: 1}, false)
	})
}
