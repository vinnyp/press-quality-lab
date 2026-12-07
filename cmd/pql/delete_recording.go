package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func validDeletionID(s string, size int) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == size && hex.EncodeToString(b) == s
}

func deleteRecordingCommand(jsonReport *bool) *cobra.Command {
	var digest, id string
	var live, dry, jsonOutput bool
	cmd := &cobra.Command{Use: "delete-recording [<set-dir> | --digest <sha256> | --grade-id <id>]", Short: "Remove a recording and its derived results",
		Args: func(cmd *cobra.Command, args []string) error {
			n := len(args)
			if cmd.Flags().Changed("digest") {
				n++
			}
			if cmd.Flags().Changed("grade-id") {
				n++
			}
			if n != 1 || len(args) > 1 || cmd.Flags().Changed("digest") && digest == "" || cmd.Flags().Changed("grade-id") && id == "" || digest != "" && !validDeletionID(digest, 32) || id != "" && (!validDeletionID(id, 16) || !live) {
				return &usageError{errors.New("select one directory, --digest sha256, or --grade-id id with --with-live")}
			}
			return nil
		}, RunE: func(cmd *cobra.Command, args []string) error {
			// Unlike a grade, this command has no QE23 report.
			if jsonReport != nil {
				*jsonReport = false
			}
			parent, err := throwaway.RunParent()
			if err != nil {
				return err
			}
			root, err := store.ApplicationSupportRoot()
			if err != nil {
				return err
			}
			directory := ""
			if len(args) == 1 {
				directory = args[0]
			}
			paths, err := deleteRecording(root, parent, directory, store.Removal{Digest: digest, GradeID: id, WithLive: live, DryRun: dry}, cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			if jsonOutput {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(paths)
			}
			for _, path := range paths {
				if _, err = fmt.Fprintln(cmd.OutOrStdout(), path); err != nil {
					return err
				}
			}
			return nil
		}}
	cmd.Flags().StringVar(&digest, "digest", "", "Remove results for a recording digest")
	cmd.Flags().StringVar(&id, "grade-id", "", "Remove live results for a grade id")
	cmd.Flags().BoolVar(&live, "with-live", false, "Also remove matching live results")
	cmd.Flags().BoolVar(&dry, "dry-run", false, "List removals without changing files")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Write one JSON list")
	return cmd
}

func deleteRecording(storeRoot, runParent, directory string, selection store.Removal, diagnostic io.Writer) (paths []string, err error) {
	paths = []string{}
	var set recording.Deletion
	if directory != "" {
		set, err = recording.InspectDeletion(directory)
		if err != nil {
			return nil, &rejectionError{2, "QL25", err.Error()}
		}
		defer func() { err = errors.Join(err, set.Close()) }()
		selection.Digest = set.Digest
		// Only the engine's own list can vouch for an incomplete set's grade id.
		if set.Digest == "" && selection.WithLive && set.GradeID != "" {
			err = recording.VisitStarted(runParent, func(s recording.Started) (bool, error) {
				if !s.Removed && s.Directory == set.Directory && s.GradeID == set.GradeID {
					selection.GradeID = s.GradeID
				}
				return false, nil
			}, true)
			if err != nil {
				return nil, err
			}
		}
		if set.Digest == "" && selection.GradeID == "" {
			if _, err = fmt.Fprintln(diagnostic, "No record removed: recording digest or grade id not verified."); err != nil {
				return nil, err
			}
		}
		for _, name := range set.Files {
			paths = append(paths, filepath.Join(set.Directory, name))
		}
		if set.Exchanges {
			paths = append(paths, filepath.Join(set.Directory, "exchanges"))
		}
		if set.Exists {
			paths = append(paths, set.Directory)
		}
	}
	coveredEntries := map[recording.Started]bool{}
	err = recording.VisitStarted(runParent, func(s recording.Started) (bool, error) {
		if s.Removed {
			return false, nil
		}
		listedDigest := s.Digest
		if directory == "" && selection.Digest != "" && listedDigest == "" {
			d, e := recording.InspectDeletion(s.Directory)
			if e != nil {
				if _, noteErr := fmt.Fprintf(diagnostic, "Cannot inspect unrelated recording %q: %q\n", s.Directory, e.Error()); noteErr != nil {
					return false, noteErr
				}
				return false, nil
			}
			listedDigest = d.Digest
			if e := d.Close(); e != nil {
				return false, e
			}
		}
		covered := directory != "" && s.Directory == set.Directory || directory == "" && selection.GradeID != "" && s.GradeID == selection.GradeID || directory == "" && selection.Digest != "" && listedDigest == selection.Digest
		coveredEntries[s] = covered
		return false, nil
	}, true, diagnostic)
	if err != nil {
		return nil, err
	}
	if selection.Digest != "" || selection.GradeID != "" {
		removed, err := store.RemoveRecordingAt(storeRoot, selection)
		if err != nil {
			return nil, err
		}
		paths = append(paths, removed...)
	}
	if directory != "" && !selection.DryRun {
		if err = set.Remove(); err != nil {
			return paths, err
		}
	}
	err = recording.VisitStarted(runParent, func(s recording.Started) (bool, error) { return coveredEntries[s], nil }, selection.DryRun, diagnostic)
	if err == nil && !selection.DryRun && selection.Digest != "" {
		err = recording.MarkRemovedDigest(runParent, selection.Digest)
	}
	return paths, err
}
