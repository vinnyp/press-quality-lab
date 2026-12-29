package judge

func (r *request) leftOut(c object) bool {
	return c != nil && c["not_run"] == "remote"
}

func (r *request) comparable(version string) bool {
	return version == "1.0" || version == "1.1"
}
