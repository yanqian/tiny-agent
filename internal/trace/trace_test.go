package trace

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"testing"
)

func TestWriterConcurrentJSONL(t *testing.T) {
	var buf bytes.Buffer
	writer := NewWriter(&buf)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			zero := int64(0)
			writer.Write(Event{Event: "model_finished", Step: i, DurationMS: &zero})
		}()
	}
	wg.Wait()
	if err := writer.Err(); err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n"))
	if len(lines) != 20 {
		t.Fatalf("lines=%d", len(lines))
	}
	seen := map[int]bool{}
	for _, line := range lines {
		var event Event
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatal(err)
		}
		if seen[event.Step] || event.DurationMS == nil || *event.DurationMS != 0 || event.Usage != nil {
			t.Fatalf("unexpected event: %+v", event)
		}
		seen[event.Step] = true
	}
}

type brokenWriter struct{ calls int }

func (w *brokenWriter) Write([]byte) (int, error) {
	w.calls++
	return 0, io.ErrClosedPipe
}

func TestWriterStopsAfterFailure(t *testing.T) {
	broken := &brokenWriter{}
	writer := NewWriter(broken)
	writer.Write(Event{Event: "run_started"})
	writer.Write(Event{Event: "run_finished"})
	if !errors.Is(writer.Err(), io.ErrClosedPipe) || broken.calls != 1 {
		t.Fatalf("calls=%d err=%v", broken.calls, writer.Err())
	}
}
