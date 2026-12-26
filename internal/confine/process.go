package confine

import (
	"fmt"
	"strings"
	"syscall"
	"time"
)

import "github.com/vinnyp/press-quality-lab/internal/throwaway"

import "github.com/vinnyp/press-quality-lab/internal/observe"

// GroupWorkspace records groups before handoff and forgets them after reaping.
type GroupWorkspace interface {
	RecordGroup(throwaway.Process) error
	ForgetGroup(int) error
}

// Invocation supplies a resolved profile and the exact program words. The loop
// owns home creation, environment construction and invocation sequencing.
type Invocation struct {
	// Executable selects a computation executable; empty selects the subject.
	Executable string
	// Stdin holds QS7's exact declared bytes; empty selects the null device.
	Stdin     string
	suiteMode string
	Workspace GroupWorkspace
	Paths     Paths
	// Env contains literal declarations. Older complete tables are checked
	// and rebuilt; the engine's environment is never inherited.
	Words, Env                 []string
	Budget                     time.Duration
	Directory                  string
	Computation, Control, Fast bool
}

// Process remains unreaped until Wait has ended its process group. Kill is also
// available to the exit funnel and the later budget controller.
type Process interface {
	Kill() error
	Wait() (observe.Run, error)
}

type groupMember struct {
	pid    int
	zombie bool
}

// groupEnded accepts an empty group or one containing only zombies. A zombie
// cannot execute; any live member still needs to be ended under QH23.
func groupEnded(members []groupMember) bool {
	for _, member := range members {
		if !member.zombie {
			return false
		}
	}
	return true
}

// exitDetail decodes Darwin kevent fields without depending on host headers.
// NOTE_EXIT_DETAIL_MASK is inside NOTE_PDATAMASK, in data, not fflags.
func exitDetail(flags uint16, fflags uint32, data int64) (uint32, error) {
	const evError = 0x4000
	const detailMask = 0x00070000
	if flags&evError != 0 {
		return 0, syscall.Errno(data)
	}
	return uint32(data) & detailMask, nil
}

// launchPlan records QH13's stream and session setup independently of spawning.
type launchPlan struct {
	stdin      string
	newSession bool
	attributes syscall.ProcAttr
}

func planLaunch(directory string, environment []string) launchPlan {
	return launchPlan{stdin: "/dev/null", newSession: true, attributes: syscall.ProcAttr{
		Dir: directory, Env: environment,
	}}
}

// permitInvocation confines suite-only hidden modes to their explicit caller.
func permitInvocation(inv Invocation) error {
	if len(inv.Words) > 0 && strings.TrimPrefix(inv.Words[0], HiddenPrefix) == "census" && strings.HasPrefix(inv.Words[0], HiddenPrefix) && inv.suiteMode != inv.Words[0] {
		return fmt.Errorf("suite-only hidden invocation requires permit")
	}
	return nil
}
