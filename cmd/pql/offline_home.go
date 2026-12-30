package main

import (
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

// OfflineHomeChanges is called only after collection, computations included.
func (s *offlineSource) OfflineHomeChanges() ([]string, grade.OfflineHomeFacts, error) {
	if s.homeGuard == nil {
		return nil, s.homeFacts, nil
	}
	changes, err := s.homeGuard.Changes()
	return changes, s.homeFacts, err
}

func (s *offlineSource) startHomeGuard() {
	if s.homeGuard != nil {
		return
	}
	file := s.resolver.Planned.Subject
	store := ""
	if value, ok := file["store"].(string); ok {
		store = value
	}
	configs := []string{}
	if store != "" {
		s.homeFacts.Compared = append(s.homeFacts.Compared, store)
	}
	if paths, ok := file["config_paths"].(strictjson.Array); ok {
		for _, v := range paths {
			if name, ok := v.(string); ok {
				configs = append(configs, name)
				s.homeFacts.Compared = append(s.homeFacts.Compared, name)
			}
		}
	}
	s.homeFacts.NothingCompared = len(s.homeFacts.Compared) == 0
	if _, exists := file["config_paths"]; !exists {
		if live, ok := file["live"].(strictjson.Object); ok {
			if paths, ok := live["config_paths"].(strictjson.Array); ok {
				s.homeFacts.LiveConfigPathsUnused = len(paths) > 0
			}
		}
	}
	s.homeGuard = unconfined.NewOfflineGuard(store, configs, s.guardAccountHome)
}
