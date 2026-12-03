package model

import "time"

type MemReport struct {
	At                time.Time  `json:"at"`
	TotalBytes        uint64     `json:"total_bytes"`
	AvailableBytes    uint64     `json:"available_bytes"`
	AppsBytes         uint64     `json:"apps_bytes"`
	PageCacheBytes    uint64     `json:"page_cache_bytes"`
	ShmemBytes        uint64     `json:"shmem_bytes"`
	SlabBytes         uint64     `json:"slab_bytes"`
	FreeBytes         uint64     `json:"free_bytes"`
	SwapUsedBytes     uint64     `json:"swap_used_bytes"`
	SwapTotalBytes    uint64     `json:"swap_total_bytes"`
	UnattributedBytes uint64     `json:"unattributed_bytes"`
	Groups            []GroupMem `json:"groups"`
}

type GroupMem struct {
	GroupKey string       `json:"group_key"`
	Kind     Kind         `json:"kind"`
	Mem      MemBreakdown `json:"mem"`
	SharePct float64      `json:"share_pct"`
}
