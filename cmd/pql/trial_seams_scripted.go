//go:build scripted

package main

import (
	"fmt"
	"io"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/store"
)

func configureTrialSeams(o commandOptions, trials *store.TrialStore, diagnostic io.Writer) {
	seams, err := parseLiveSeams(o)
	if err != nil {
		return
	}
	if fault := seams["trial-store-fault"]; fault != "" {
		switch fault {
		case "launch", "sent", "pools", "observation":
			trials.FailTrialRename(fault + ".json")
			return
		}
		trials.AfterTrialWrite(func(kind string) error {
			if fault == "scan" && kind == "sent.json" {
				trials.LeaveTrialValueUnmasked("echo_result")
			}
			if fault == "transcript" && kind == "transcript.jsonl" {
				return fmt.Errorf("synthetic transcript publication fault")
			}
			return nil
		})
		return
	}
	point := seams["trial-kill-point"]
	if point == "" {
		return
	}
	trials.AfterTrialWrite(func(kind string) error {
		if kind != point {
			return nil
		}
		if _, err := fmt.Fprintf(diagnostic, "trial-kill-point:%s\n", point); err != nil {
			return err
		}
		for {
			time.Sleep(time.Second)
		}
	})
}

func validTrialKillPoint(point string) bool {
	switch point {
	case "launch.json", "sent.json", "transcript.jsonl", "observation.json":
		return true
	}
	return false
}
