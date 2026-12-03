package model

import (
	"encoding/json"
	"testing"
)

func TestUsage_JSON_RoundTrip(t *testing.T) {
	for u := UsageUnknown; u <= UsageDead; u++ {
		b, err := json.Marshal(u)
		if err != nil {
			t.Fatal(err)
		}
		var got Usage
		if err := json.Unmarshal(b, &got); err != nil || got != u {
			t.Errorf("round trip %d: %v %v", u, got, err)
		}
	}
}
