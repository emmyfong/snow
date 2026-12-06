package eval

import (
	"cmp"
	"slices"

	"github.com/emmyfong/snow/pkg/api"
)

// TotalUsage adds the observable usage of several trials. Each trial is a
// separate conversation, so its totals add once. A mix of priced and unpriced
// trials makes the cost a lower bound.
func TotalUsage(results []Result) api.UsageState {
	var (
		st          api.UsageState
		models      = map[string]*api.UsageModel{}
		notes       = map[string]bool{}
		anyUsage    bool
		anyPriced   bool
		anyUnpriced bool
	)
	for _, r := range results {
		u := r.Usage
		st.Turns += u.Turns
		st.Unknown += u.Unknown
		st.Incomplete += u.Incomplete
		st.Totals.Input += u.Totals.Input
		st.Totals.Output += u.Totals.Output
		st.Totals.CacheRead += u.Totals.CacheRead
		st.Totals.CacheWrite += u.Totals.CacheWrite
		if hasUsage(u.Totals) {
			anyUsage = true
			if u.Totals.Priced {
				anyPriced = true
			} else {
				anyUnpriced = true
			}
		}
		if u.Totals.Priced {
			st.Totals.Cost += u.Totals.Cost
		}
		if u.Totals.LowerBound {
			st.Totals.LowerBound = true
		}
		for _, m := range u.Models {
			key := m.Model
			if key == "" {
				key = "unknown"
			}
			mm := models[key]
			if mm == nil {
				mm = &api.UsageModel{Model: m.Model, Priced: true}
				models[key] = mm
			}
			mm.Input += m.Input
			mm.Output += m.Output
			mm.CacheRead += m.CacheRead
			mm.CacheWrite += m.CacheWrite
			mm.Priced = mm.Priced && m.Priced
			if m.Priced {
				mm.Cost += m.Cost
			}
		}
		for _, n := range u.Notes {
			notes[n] = true
		}
	}
	st.Totals.Priced = anyUsage && anyPriced && !anyUnpriced
	if anyPriced && anyUnpriced {
		// The priced trials are a lower bound when others have no price.
		st.Totals.LowerBound = true
	}
	st.Models = sortedUsageModels(models)
	for n := range notes {
		st.Notes = append(st.Notes, n)
	}
	slices.Sort(st.Notes)
	if len(st.Notes) > api.MaxUsageNotes {
		st.Notes = st.Notes[:api.MaxUsageNotes]
	}
	return st
}

// hasUsage reports whether a total counts any token.
func hasUsage(t api.UsageTotals) bool {
	return t.Input+t.Output+t.CacheRead+t.CacheWrite > 0
}

// sortedUsageModels merges model rows by name, largest first.
func sortedUsageModels(models map[string]*api.UsageModel) []api.UsageModel {
	out := make([]api.UsageModel, 0, len(models))
	for _, m := range models {
		out = append(out, *m)
	}
	slices.SortFunc(out, func(a, b api.UsageModel) int {
		if at, bt := a.Input+a.Output, b.Input+b.Output; at != bt {
			if at > bt {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Model, b.Model)
	})
	if len(out) > api.MaxUsageModels {
		out = out[:api.MaxUsageModels]
	}
	return out
}
