package throwaway

// ProcessExited observes a leader without reaping it, preserving its identity
// until its group has been ended.
func ProcessExited(pid int) (bool, error) {
	f, err := processFields(pid)
	if err != nil {
		return false, err
	}
	return f[0] == "Z" || f[0] == "X", nil
}
