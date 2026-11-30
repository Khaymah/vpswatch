package model

import (
	"encoding/json"
	"testing"
)

func TestVerdict_JSON_RoundTrip(t *testing.T) {
	for v := VerdictUnknown; v <= VerdictUnstable; v++ {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal %d: %v", v, err)
		}
		var got Verdict
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatalf("unmarshal %s: %v", b, err)
		}
		if got != v {
			t.Errorf("round trip %d: got %d via %s", v, got, b)
		}
	}
}

func TestVerdict_MarshalText_EncodesName(t *testing.T) {
	b, err := json.Marshal(Finding{Verdict: VerdictLeaking})
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	if raw["verdict"] != "leaking" {
		t.Errorf("verdict encoded as %v, want \"leaking\"", raw["verdict"])
	}
}

func TestVerdict_MarshalText_RejectsOutOfRange(t *testing.T) {
	if _, err := Verdict(200).MarshalText(); err == nil {
		t.Error("expected error for out-of-range verdict")
	}
}

func TestVerdict_UnmarshalText_RejectsUnknownName(t *testing.T) {
	var v Verdict
	if err := v.UnmarshalText([]byte("on-fire")); err == nil {
		t.Error("expected error for unknown verdict name")
	}
}

func TestVerdict_String_OutOfRange(t *testing.T) {
	if got := Verdict(200).String(); got != "model.Verdict(200)" {
		t.Errorf("got %q", got)
	}
}

func TestCause_JSON_RoundTrip(t *testing.T) {
	for c := CauseUnknown; c <= CauseSteal; c++ {
		b, err := json.Marshal(c)
		if err != nil {
			t.Fatalf("marshal %d: %v", c, err)
		}
		var got Cause
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatalf("unmarshal %s: %v", b, err)
		}
		if got != c {
			t.Errorf("round trip %d: got %d via %s", c, got, b)
		}
	}
}

func TestCPUBreakdown_BusyPct_ExcludesIOWaitAndSteal(t *testing.T) {
	c := CPUBreakdown{UserPct: 10, NicePct: 1, SystemPct: 5, IRQPct: 1, SoftIRQPct: 3, IOWaitPct: 30, StealPct: 40, IdlePct: 10}
	if got := c.BusyPct(); got != 20 {
		t.Errorf("BusyPct = %v, want 20", got)
	}
}

func TestProcKey_String(t *testing.T) {
	if got := (ProcKey{PID: 1234, StartTime: 98765}).String(); got != "1234@98765" {
		t.Errorf("got %q", got)
	}
}
