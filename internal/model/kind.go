package model

type Kind string

const (
	KindUnknown     Kind = "unknown"
	KindKernel      Kind = "kernel"
	KindCronJob     Kind = "cron-job"
	KindUserSession Kind = "user-session"
)
