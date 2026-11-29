package lxc

import "time"

const (
	// DefaultTimeout bounds read-only LXC list and info commands.
	DefaultTimeout = 5 * time.Second
	// ActionTimeout bounds LXC container lifecycle operations (start, stop, restart).
	ActionTimeout = 15 * time.Second
	// InfoItemTimeout bounds per-container info calls in classic LXC mode.
	InfoItemTimeout = 2 * time.Second
	// MaxOutputBytes caps captured stdout/stderr per command (4 MiB).
	MaxOutputBytes int64 = 4 * 1024 * 1024
	// MaxClassicInfoContainers bounds total lxc-info fan-out calls.
	MaxClassicInfoContainers = 64
	// ClassicInfoConcurrency caps simultaneous lxc-info subprocesses.
	ClassicInfoConcurrency = 4
)

// Summary status values for the Linux LXC backend.
const (
	StatusAvailable        = "available"
	StatusNotInstalled     = "not_installed"
	StatusPermissionDenied = "permission_denied"
	StatusError            = "error"
)

// Detected Linux LXC backend CLI types.
const (
	BackendNone    = ""
	BackendIncus   = "incus"
	BackendLXD     = "lxd"
	BackendClassic = "lxc"
)

// Container represents a monitored Linux LXC, LXD, or Incus container.
type Container struct {
	Name          string
	State         string
	Type          string
	IPv4          string
	IPv6          string
	PID           int
	MemoryBytes   int64
	MemoryDisplay string
	Autostart     string
	Image         string
	Architecture  string
	CreatedAt     string
	Backend       string
}

// Summary contains Linux LXC runtime status and discovered containers.
type Summary struct {
	Available         bool
	Status            string
	Backend           string
	Error             string
	RunningContainers int
	StoppedContainers int
	Containers        []Container
}
