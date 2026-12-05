package main

import (
	"io"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

type sessionBlockedWriter struct{ entered, release chan struct{} }

func (w sessionBlockedWriter) Write(p []byte) (int, error) {
	select {
	case <-w.entered:
	default:
		close(w.entered)
	}
	<-w.release
	return 0, io.ErrClosedPipe
}

func TestSessionPlaybackWhileSendBlocked(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	s := &session{writer: relaywire.NewWriter(sessionBlockedWriter{entered, release}, 8), waiting: map[string]chan *relaywire.Playback{"one": make(chan *relaywire.Playback, 1)}}
	sent := make(chan error, 1)
	go func() { sent <- s.send(&relaywire.Final{}) }()
	<-entered
	played := make(chan error, 1)
	go func() { played <- s.playback(&relaywire.Playback{ID: "one"}) }()
	select {
	case err := <-played:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(time.Second):
		t.Error("playback blocked behind send")
	}
	close(release)
	if err := <-sent; err != io.ErrClosedPipe {
		t.Fatal(err)
	}
	select {
	case <-s.waiting["one"]:
	case <-time.After(time.Second):
		t.Fatal("playback not delivered")
	}
}
