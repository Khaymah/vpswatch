package model

import "time"

type Finding struct {
	ID        int64     `json:"id"`
	GroupKey  string    `json:"group_key"`
	Rule      string    `json:"rule"`
	Verdict   Verdict   `json:"verdict"`
	Evidence  string    `json:"evidence"`
	Advice    string    `json:"advice"`
	FirstSeen time.Time `json:"first_seen"`
	LastSeen  time.Time `json:"last_seen"`
	Resolved  bool      `json:"resolved"`
}
