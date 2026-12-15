package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/vinnyp/press-quality-lab/internal/store"
)

func steeringCommand() *cobra.Command {
	parent := &cobra.Command{Use: "steering", Short: "Manage stored steering trials"}
	var trialRoot, beforeText string
	var dryRun, jsonOutput bool
	seams := commandOptions{Mode: "live"}
	var before *time.Time
	command := &cobra.Command{Use: "delete-transcripts <subject-file>", Short: "Delete stored trial transcripts",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 || args[0] == "" || strings.ContainsRune(args[0], 0) {
				return &usageError{errors.New("one subject-file path is required")}
			}
			if beforeText != "" {
				parsed, err := time.Parse(time.RFC3339, beforeText)
				if err != nil {
					return &usageError{err}
				}
				// Stored end times are whole seconds. Preserve a positive
				// fraction even when the parser truncates it below a nanosecond.
				if dot := strings.IndexByte(beforeText, '.'); dot >= 0 && parsed.Nanosecond() == 0 {
					for i := dot + 1; i < len(beforeText) && beforeText[i] >= '0' && beforeText[i] <= '9'; i++ {
						if beforeText[i] != '0' {
							parsed = parsed.Add(time.Nanosecond)
							break
						}
					}
				}
				before = &parsed
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			if cmd.Flags().Changed("before") && beforeText == "" {
				return &usageError{errors.New("--before requires an RFC 3339 time")}
			}
			if e := validateLiveSeams(seams); e != nil {
				return &rejectionError{2, "QL58", e.Error()}
			}
			for _, seam := range seams.Seams {
				if !strings.HasPrefix(seam, "clock=") {
					return &rejectionError{2, "QL58", "only clock is accepted for transcript deletion"}
				}
			}
			scripted := cmd.Flags().Changed("trial-store")
			if scripted && !scriptedSteeringFlags() {
				return &rejectionError{2, "QL58", "scripted flags unavailable"}
			}
			root, err := store.ApplicationSupportRoot()
			if err != nil {
				return err
			}
			live := filepath.Join(root, "steering")
			if scripted {
				target, e := store.ResolveSteeringPath(trialRoot)
				if e != nil {
					return e
				}
				inside, e := store.SteeringPathInside(live, target)
				if e != nil {
					return e
				}
				if inside {
					return &rejectionError{2, "QL58", "scripted store overlaps live store"}
				}
				trialRoot = target
			} else {
				trialRoot = live
			}
			engine, err := store.New(root)
			if err != nil {
				return err
			}
			lock, err := engine.LockTranscriptSubject(args[0])
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, lock.Close()) }()
			trials, err := store.NewTrialStore(trialRoot, "", nil)
			if err != nil {
				return err
			}
			list, err := trials.DeleteTranscripts(lock.Subject, before, steeringNow(seams), dryRun)
			if err != nil {
				return err
			}
			if jsonOutput {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(list)
			}
			for _, transcript := range list.Transcripts {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%d %s\n", transcript.Launch, transcript.SHA256); err != nil {
					return err
				}
			}
			return nil
		},
	}
	addLiveSeamFlag(command, &seams)
	command.Flags().StringVar(&trialRoot, "trial-store", "", "Scripted trial store (test builds only)")
	command.Flags().StringVar(&beforeText, "before", "", "Delete trials ending before this RFC 3339 time")
	command.Flags().BoolVar(&dryRun, "dry-run", false, "List transcripts without deleting them")
	command.Flags().BoolVar(&jsonOutput, "json", false, "Write the deletion list as one JSON line")
	parent.AddCommand(command)
	return parent
}
