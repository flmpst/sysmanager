package state

import (
	"os"
	"time"
)

type PackageSource string

const (
	SourceOfficial  PackageSource = "official"
	SourceCommunity PackageSource = "community"
	SourceUser      PackageSource = "user"
)

type PackageState struct {
	Name      string        `json:"name"`
	Version   string        `json:"version"`
	Arch      string        `json:"arch,omitempty"`
	Source    PackageSource `json:"source"`
	Essential bool          `json:"essential,omitempty"`
}

type ConfigFileState struct {
	Path     string      `json:"path"`
	Content  []byte      `json:"content,omitempty"`
	Checksum string      `json:"checksum"`
	Mode     os.FileMode `json:"mode,omitempty"`
}

type ServiceState struct {
	Name        string `json:"name"`
	Enabled     bool   `json:"enabled"`
	Running     bool   `json:"running"`
	Masked      bool   `json:"masked,omitempty"`
	Description string `json:"description,omitempty"`
}

type BootState struct {
	KernelVersion string   `json:"kernel_version,omitempty"`
	Initramfs     string   `json:"initramfs,omitempty"`
	Bootloader    string   `json:"bootloader,omitempty"`
	KernelParams  []string `json:"kernel_params,omitempty"`
}

type HardwareDevice struct {
	Model  string `json:"model"`
	Driver string `json:"driver,omitempty"`
	Vendor string `json:"vendor,omitempty"`
}

type CPUInfo struct {
	Model   string `json:"model,omitempty"`
	Cores   int    `json:"cores,omitempty"`
	Threads int    `json:"threads,omitempty"`
	MaxMHz  string `json:"max_mhz,omitempty"`
}

type MemoryInfo struct {
	TotalKB int64 `json:"total_kb,omitempty"`
	AvailKB int64 `json:"avail_kb,omitempty"`
}

type SystemInfo struct {
	Hostname  string `json:"hostname,omitempty"`
	Kernel    string `json:"kernel,omitempty"`
	OS        string `json:"os,omitempty"`
	OSVersion string `json:"os_version,omitempty"`
	Arch      string `json:"arch,omitempty"`
}

type FilesystemInfo struct {
	MountPoint string `json:"mount_point"`
	Device     string `json:"device,omitempty"`
	FSType     string `json:"fs_type,omitempty"`
	TotalBytes int64  `json:"total_bytes,omitempty"`
	AvailBytes int64  `json:"avail_bytes,omitempty"`
}

type HardwareState struct {
	System         SystemInfo       `json:"system,omitempty"`
	GPU            []HardwareDevice `json:"gpu,omitempty"`
	Network        []HardwareDevice `json:"network,omitempty"`
	Audio          []HardwareDevice `json:"audio,omitempty"`
	CPU            *CPUInfo         `json:"cpu,omitempty"`
	Memory         *MemoryInfo      `json:"memory,omitempty"`
	Filesystems    []FilesystemInfo `json:"filesystems,omitempty"`
	VirtualMachine bool             `json:"virtual_machine,omitempty"`
}

type SystemState struct {
	Packages   map[string]PackageState    `json:"packages"`
	Configs    map[string]ConfigFileState `json:"configs"`
	Services   map[string]ServiceState    `json:"services"`
	Boot       BootState                  `json:"boot"`
	Hardware   HardwareState              `json:"hardware"`
	CapturedAt time.Time                  `json:"captured_at"`
}

func NewSystemState() *SystemState {
	return &SystemState{
		Packages: make(map[string]PackageState),
		Configs:  make(map[string]ConfigFileState),
		Services: make(map[string]ServiceState),
	}
}
