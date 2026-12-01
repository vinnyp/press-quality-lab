//go:build darwin && arm64

package confine

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

// CensusHidden asks about exactly one operation after publishing readiness.
func CensusHidden(name string) int {
	if !ValidCensusOperation(name) {
		return 64
	}
	if err := selfTestOutput("attempt_census\n"); err != nil {
		return LauncherFailed
	}
	rc, errno := censusQuery(name)
	if err := selfTestOutput(fmt.Sprintf("census rc=%d errno=%d\n", rc, errno)); err != nil {
		return LauncherFailed
	}
	return 0
}

func censusQuery(name string) (int32, unix.Errno) {
	symbol := []byte("SANDBOX_CHECK_NO_REPORT\x00")
	// Darwin's RTLD_DEFAULT is (void *)-2. Resolve the exported data,
	// rather than assuming a value for the release's no-report flag.
	address, _, lookupErr := serviceSyscall(censusDlsymAddr, ^uintptr(1), uintptr(unsafe.Pointer(&symbol[0])), 0)
	runtime.KeepAlive(symbol)
	if lookupErr != 0 {
		return -1, lookupErr
	}
	if address == 0 {
		return -1, unix.ENOSYS
	}
	flag := censusNoReportValue(address)
	operation := append([]byte(name), 0)
	// sandbox_check has three fixed arguments and no variadic argument here.
	result, _, errno := serviceSyscall(censusCheckAddr, uintptr(unix.Getpid()), uintptr(unsafe.Pointer(&operation[0])), uintptr(flag))
	runtime.KeepAlive(operation)
	return int32(result), errno
}

func censusNoReportValue(address uintptr) int32

var censusCheckAddr uintptr
var censusDlsymAddr uintptr

//go:cgo_import_dynamic pql_sandbox_check sandbox_check "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic pql_census_dlsym dlsym "/usr/lib/libSystem.B.dylib"
