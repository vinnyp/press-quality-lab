//go:build darwin && arm64 && !necessity_test

package confine

func allowanceProbe(name, target, pidText string) (bool, int) { return false, 0 }
