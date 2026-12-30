package throwaway

// ScanLiveHomeStandalone operates on an owner-created home without workspace provenance.
func ScanLiveHomeStandalone(home string, o LiveScanOptions) (ScanResult, error) {
	return ScanLiveHome(home, o, standaloneWorkspace)
}

// PrepareLiveHomeStandalone operates on an owner-created home without workspace provenance.
func PrepareLiveHomeStandalone(home string) (err error) {
	return PrepareLiveHome(home, standaloneWorkspace)
}

// SnapshotHomeStandalone operates on an owner-created home without workspace provenance.
func SnapshotHomeStandalone(home string) (HomeSnapshot, error) {
	return SnapshotHome(home, standaloneWorkspace)
}

// SnapshotPlantedStandalone operates on an owner-created home without workspace provenance.
func SnapshotPlantedStandalone(home, name, digest string) (HomeSnapshot, error) {
	return SnapshotPlanted(home, name, digest, standaloneWorkspace)
}

// CopySeedStandalone operates on an owner-created home without workspace provenance.
func CopySeedStandalone(seed, home string) (err error) {
	return CopySeed(seed, home, standaloneWorkspace)
}

// PlantCanaryStandalone operates on an owner-created home without workspace provenance.
func PlantCanaryStandalone(home, name, token string) (canary string, err error) {
	return PlantCanary(home, name, token, standaloneWorkspace)
}

// InspectHomeFileStandalone operates on an owner-created home without workspace provenance.
func InspectHomeFileStandalone(home, name string) (facts FileFacts, err error) {
	return InspectHomeFile(home, name, standaloneWorkspace)
}

// WriteHomeFilesStandalone operates on an owner-created home without workspace provenance.
func WriteHomeFilesStandalone(home string, files []NamedFile) (err error) {
	return WriteHomeFiles(home, files, standaloneWorkspace)
}

// EmptyHomeStandalone operates on an owner-created home without workspace provenance.
func EmptyHomeStandalone(home string) (err error) { return EmptyHome(home, standaloneWorkspace) }

// PlantGivenCanaryStandalone operates on an owner-created home without workspace provenance.
func PlantGivenCanaryStandalone(home, name, token, canary string) (digest string, err error) {
	return PlantGivenCanary(home, name, token, canary, standaloneWorkspace)
}

// BackdatePlantedStandalone operates on an owner-created home without workspace provenance.
func BackdatePlantedStandalone(home, name string) (facts FileFacts, err error) {
	return BackdatePlanted(home, name, standaloneWorkspace)
}

// AppendStoreControlStandalone operates on an owner-created home without workspace provenance.
func AppendStoreControlStandalone(home, name string) (err error) {
	return AppendStoreControl(home, name, standaloneWorkspace)
}

// ScanHomeStandalone operates on an owner-created home without workspace provenance.
func ScanHomeStandalone(home, planted string, forms []ScanForm, stdout, stderr []byte, cut bool) (ScanResult, error) {
	return ScanHome(home, planted, forms, stdout, stderr, cut, standaloneWorkspace)
}
