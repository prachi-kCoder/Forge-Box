package model

import "time"

type State string

const (
	Created State = "created"
	Running State = "running"
	Stopped State = "stopped"
)

type Limits struct {
	MemoryBytes int64 `json:"memory_bytes,omitempty"`
	CPUPercent  int   `json:"cpu_percent,omitempty"`
	Pids        int   `json:"pids,omitempty"`
}

type Container struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	RootFS    string    `json:"rootfs"`
	Command   []string  `json:"command"`
	State     State     `json:"state"`
	PID       int       `json:"pid,omitempty"`
	ExitCode  *int      `json:"exit_code,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Limits    Limits    `json:"limits"`
	Hostname  string    `json:"hostname,omitempty"`
	SeccompDeny []string `json:"seccomp_deny,omitempty"`
}

type Stats struct {
	MemoryCurrent int64  `json:"memory_current_bytes"`
	MemoryMax     string `json:"memory_max"`
	CPUUsageUsec  uint64 `json:"cpu_usage_usec"`
	PidsCurrent   int64  `json:"pids_current"`
	PidsMax       string `json:"pids_max"`
}
