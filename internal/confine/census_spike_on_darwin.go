//go:build darwin && arm64 && censusspike

package confine

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

func censusSpike(c *Copies, subject, computation Invocation) {
	names := strings.Fields(os.Getenv("PQL_CENSUS_SPIKE_NAMES"))
	if len(names) == 0 {
		return
	}
	total := time.Now()
	for i, inv := range []Invocation{subject, computation} {
		profile := []string{"subject", "computation"}[i]
		start := time.Now()
		var duration time.Duration
		for _, name := range names {
			inv.Words = []string{CensusMode, name}
			run, err := runControl(c, inv)
			duration = time.Since(start)
			row := map[string]any{
				"profile": profile, "name": name, "run": run,
			}
			if err != nil {
				row["error"] = err.Error()
			}
			censusSpikeWrite(row)
		}
		censusSpikeWrite(map[string]any{"profile": profile, "duration_ns": duration.Nanoseconds(), "queries": len(names)})
	}
	censusSpikeWrite(map[string]any{"profile": "total", "duration_ns": time.Since(total).Nanoseconds()})
	start := time.Now()
	for range 25 {
		rc, errno := censusSpikeControl()
		censusSpikeWrite(map[string]any{
			"profile": "control", "name": "file-read-data", "rc": rc, "errno": errno,
		})
	}
	censusSpikeWrite(map[string]any{"profile": "control", "duration_ns": time.Since(start).Nanoseconds(), "queries": 25})
}

func censusSpikeWrite(row map[string]any) {
	data, err := json.Marshal(row)
	if err != nil {
		fmt.Fprintln(os.Stderr, "pql-census-spike: {\"error\":\"encode failed\"}")
		return
	}
	fmt.Fprintf(os.Stderr, "pql-census-spike: %s\n", data)
}

// censusSpikeControl queries a nonexistent process outside confinement.
func censusSpikeControl() (int32, unix.Errno) {
	symbol := []byte("SANDBOX_CHECK_NO_REPORT\x00")
	address, _, errno := serviceSyscall(censusDlsymAddr, ^uintptr(1), uintptr(unsafe.Pointer(&symbol[0])), 0)
	runtime.KeepAlive(symbol)
	if errno != 0 {
		return -1, errno
	}
	if address == 0 {
		return -1, unix.ENOSYS
	}
	flag := censusNoReportValue(address)
	name := []byte("file-read-data\x00")
	rc, _, errno := serviceSyscall(censusCheckAddr, 2147483647, uintptr(unsafe.Pointer(&name[0])), uintptr(flag))
	runtime.KeepAlive(name)
	return int32(rc), errno
}
