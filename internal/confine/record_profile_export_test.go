package confine

// RecordingProfileForTest renders fixed variant text without invocation lines.
func RecordingProfileForTest(computation bool) string {
	return render(computation, false, 0, 0, 0)
}
