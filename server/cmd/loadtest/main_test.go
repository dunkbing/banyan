package main

import (
	"fmt"
	"testing"
	"time"
)

func TestAFrameIsCountedOnce(t *testing.T) {
	u := &user{received: map[int]time.Duration{}}
	sent := time.Now()
	frame := fmt.Appendf(nil, `{"event":{"body":"%s7:%d status update"},"seq":12,"topic":"chat"}`, marker, sent.UnixMicro())
	u.take([]byte(`{"epoch":"e","presence":[],"seq":11,"type":"hello"}`))
	u.take(frame)
	u.take(frame)
	if len(u.received) != 1 || u.received[7] <= 0 || u.epoch != "e" || u.seq != 12 {
		t.Fatalf("%v %s %d", u.received, u.epoch, u.seq)
	}
	// sent before the connection opened again: a replay, with no delay to measure
	u.resumed = sent.Add(time.Second)
	u.take(fmt.Appendf(nil, `{"event":{"body":"%s8:%d status update"},"seq":13}`, marker, sent.UnixMicro()))
	if delay, found := u.received[8]; !found || delay != 0 {
		t.Fatalf("replayed: %v %v", delay, found)
	}
}
