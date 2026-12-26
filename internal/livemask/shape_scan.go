package livemask

// ShapeValues returns normalized known-shape values, never registering them in
// a masker. Callers keep them in memory only and publish places, not values.
func ShapeValues(text string) []string {
	var out []string
	seen := map[string]bool{}
	for reading := range readings(text) {
		mode := reading.Mode
		if mode != 0 && mode != 1 {
			continue
		}
		raw := reading.Text
		for _, p := range shapes() {
			re := p.re
			if mode == 1 {
				re = p.normalized
			}
			for _, loc := range re.FindAllStringIndex(raw, -1) {
				a, b := loc[0], loc[1]
				if a > 0 && p.first.MatchString(raw[a-1:a]) || b < len(raw) && p.last.MatchString(raw[b:b+1]) {
					continue
				}
				v, _ := normalized(raw[a:b], 1)
				if !seen[v] {
					seen[v] = true
					out = append(out, v)
				}
			}
		}
	}
	return out
}
