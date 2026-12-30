package store

// newBaseline20Shape keeps legacy readers unchanged. Offline baselines retain
// only their rules provenance; live lanes retain QR5's standings.
func newBaseline20Shape(offline bool) *shape {
	s := newBaseline15Shape()
	s.fields["baseline_version"], s.fields["spec_version"] = enum("2.0"), enum("2.0")
	if offline {
		s.fields["lane"] = enum("offline")
		delete(s.fields, "standings")
		name := str()
		name.pattern = approvedNamePattern
		s.fields["rules"] = fields(map[string]*shape{"judge": hash(), "conformance": hash(), "approved": null(name)})
	}
	return s
}
