package dom

import (
	"github.com/yogisalomo/goowee/internal/engine"
)

// SplitDraws separates a batch's canvas draws (engine.MutDraw) from the rest.
// The bridge applies the rest as one batch and then sends each draw's buffer
// as bytes, so the batch encoders never see a draw. With no draw in muts it
// returns muts, nil without allocating.
func SplitDraws(muts []engine.Mutation) (rest, draws []engine.Mutation) {
	first := -1
	for i := range muts {
		if muts[i].Type == engine.MutDraw {
			first = i
			break
		}
	}
	if first < 0 {
		return muts, nil
	}
	rest = make([]engine.Mutation, 0, len(muts)-1)
	rest = append(rest, muts[:first]...)
	for _, m := range muts[first:] {
		if m.Type == engine.MutDraw {
			draws = append(draws, m)
		} else {
			rest = append(rest, m)
		}
	}
	return rest, draws
}
