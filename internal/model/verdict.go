package model

import "fmt"

type Verdict uint8

const (
	VerdictUnknown Verdict = iota
	VerdictOK
	VerdictWasteful
	VerdictLeaking
	VerdictStarved
	VerdictUnstable
)

var verdictNames = []string{"unknown", "ok", "wasteful", "leaking", "starved", "unstable"}

func (v Verdict) String() string { return enumName(verdictNames, v) }

func (v Verdict) MarshalText() ([]byte, error) { return marshalEnum(verdictNames, v) }

func (v *Verdict) UnmarshalText(b []byte) error { return unmarshalEnum(verdictNames, b, v) }

type Cause uint8

const (
	CauseUnknown Cause = iota
	CauseCPU
	CauseIOWait
	CauseSteal
)

var causeNames = []string{"unknown", "cpu", "iowait", "steal"}

func (c Cause) String() string { return enumName(causeNames, c) }

func (c Cause) MarshalText() ([]byte, error) { return marshalEnum(causeNames, c) }

func (c *Cause) UnmarshalText(b []byte) error { return unmarshalEnum(causeNames, b, c) }

func enumName[T ~uint8](names []string, v T) string {
	if int(v) < len(names) {
		return names[v]
	}
	return fmt.Sprintf("%T(%d)", v, uint8(v))
}

func marshalEnum[T ~uint8](names []string, v T) ([]byte, error) {
	if int(v) >= len(names) {
		return nil, fmt.Errorf("model: invalid %T %d", v, uint8(v))
	}
	return []byte(names[v]), nil
}

func unmarshalEnum[T ~uint8](names []string, b []byte, dst *T) error {
	s := string(b)
	for i, n := range names {
		if n == s {
			*dst = T(i)
			return nil
		}
	}
	return fmt.Errorf("model: unknown %T %q", *dst, s)
}
