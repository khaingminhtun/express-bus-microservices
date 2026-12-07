package events

import (
	"encoding/json"
	"testing"
	"time"
)

func TestNewEnvelope(t *testing.T) {
	start := time.Now()
	e, err := NewEnvelope(AuthGateApproved, map[string]int{"gate": 1})
	if err != nil {
		t.Fatal(err)
	}
	if e.EventID.Version() != 7 || e.Topic != AuthGateApproved || e.OccurredAt.Before(start) || e.OccurredAt.Location() != time.UTC || string(e.Payload) != `{"gate":1}` {
		t.Fatalf("unexpected envelope %+v", e)
	}
	data, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Envelope
	if err = json.Unmarshal(data, &decoded); err != nil || decoded.EventID != e.EventID {
		t.Fatalf("round trip: %+v, %v", decoded, err)
	}
	if _, err = NewEnvelope(AuthGateApproved, make(chan int)); err == nil {
		t.Fatal("accepted invalid payload")
	}
}
