package decide

import "testing"

func TestRefusalSeedListing(t *testing.T) {
	for _, seed := range []bool{false, true} {
		ch, f := refusalFixture()
		f.SeedHasContent = seed
		r := level7(ch, passing(), Evidence{Refusal: f})
		if r.Refusal == nil || r.Refusal.SeedHasContent == nil || *r.Refusal.SeedHasContent != seed {
			t.Fatalf("seed %v: %+v", seed, r.Refusal)
		}
	}
}
