package main

import (
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"strings"
	"testing"
)

func TestStreamLearnedEndWithoutCloseError(t *testing.T) {
	m := livemask.New(nil, nil)
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: m})
	if err != nil {
		t.Fatal(err)
	}
	s := &liveCommandSource{store: store}
	if err := s.invocationEnd(nil, nil); err != nil {
		t.Fatalf("control: %v", err)
	}
	var stdout strings.Builder
	for i := 0; i < 4096; i++ {
		fmt.Fprintf(&stdout, "AKIA%016d ", i)
	}
	store.LearnText(stdout.String())
	var end *livecapture.LearnedBoundEnd
	if err := s.invocationEnd(nil, nil); !errors.As(err, &end) {
		t.Fatalf("stream end lost with clean close: %v", err)
	}
}
