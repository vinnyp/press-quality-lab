package judge

type rulesVersion string

const (
	rules10 rulesVersion = "1.0"
	rules11 rulesVersion = "1.1"
)

// Judge11 decides a request under rulebook 1.1 without consulting external state.
func Judge11(input []byte) ([]byte, int) { return judgeVersion(input, rules11) }

func (r *request) leftOut(c object) bool {
	return r.version == rules11 && c != nil && c["not_run"] == "remote"
}

func (r *request) comparable(version string) bool {
	return version == "1.0" || r.version == rules11 && version == "1.1"
}
