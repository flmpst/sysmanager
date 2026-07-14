package hardware

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"codeberg.org/flmp/sysmanager/libsyscore/state"
)

func statfs(path string) (*syscall.Statfs_t, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

type LinuxBackend struct{}

func New() *LinuxBackend {
	return &LinuxBackend{}
}

func (b *LinuxBackend) Detect() (*state.HardwareState, error) {
	gpu, _ := b.GPU()
	net, _ := b.Network()
	audio, _ := b.Audio()
	cpu := b.detectCPU()
	mem := b.detectMemory()

	return &state.HardwareState{
		System:         b.detectSystem(),
		GPU:            gpu,
		Network:        net,
		Audio:          audio,
		CPU:            cpu,
		Memory:         mem,
		Filesystems:    b.detectFilesystems(),
		VirtualMachine: b.detectVM(),
	}, nil
}

func (b *LinuxBackend) detectSystem() state.SystemInfo {
	info := state.SystemInfo{}
	if h, err := os.Hostname(); err == nil {
		info.Hostname = h
	}
	if d, err := os.ReadFile("/proc/version"); err == nil {
		info.Kernel = strings.TrimSpace(strings.SplitN(string(d), " ", 3)[2])
	}
	if d, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, line := range strings.Split(string(d), "\n") {
			if strings.HasPrefix(line, "PRETTY_NAME=") {
				info.OS = strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), "\"")
			}
			if strings.HasPrefix(line, "VERSION_ID=") {
				info.OSVersion = strings.Trim(strings.TrimPrefix(line, "VERSION_ID="), "\"")
			}
		}
	}
	info.Arch = runtime.GOARCH
	return info
}

func (b *LinuxBackend) detectFilesystems() []state.FilesystemInfo {
	if runtime.GOOS != "linux" {
		return nil
	}
	f, err := os.Open("/proc/mounts")
	if err != nil {
		return nil
	}
	defer f.Close()

	var fses []state.FilesystemInfo
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 3 {
			continue
		}
		dev := parts[0]
		mnt := parts[1]
		fsType := parts[2]
		// skip pseudo filesystems
		if !strings.HasPrefix(dev, "/") || strings.HasPrefix(mnt, "/sys") || strings.HasPrefix(mnt, "/proc") || strings.HasPrefix(mnt, "/dev") {
			continue
		}
		finfo := state.FilesystemInfo{MountPoint: mnt, Device: dev, FSType: fsType}
		if stat, err := statfs(mnt); err == nil {
			finfo.TotalBytes = int64(stat.Blocks * uint64(stat.Bsize))
			finfo.AvailBytes = int64(stat.Bavail * uint64(stat.Bsize))
		}
		fses = append(fses, finfo)
		if len(fses) >= 8 {
			break
		}
	}
	return fses
}

func (b *LinuxBackend) GPU() ([]state.HardwareDevice, error) {
	return pciClass("0300") // VGA controller
}

func (b *LinuxBackend) Network() ([]state.HardwareDevice, error) {
	return pciClass("0200") // Ethernet controller
}

func (b *LinuxBackend) Audio() ([]state.HardwareDevice, error) {
	return pciClass("0403") // Audio device
}

func pciClass(class string) ([]state.HardwareDevice, error) {
	if runtime.GOOS != "linux" {
		return nil, nil
	}
	cmd := exec.Command("lspci", "-mm", "-n")
	out, err := cmd.Output()
	if err != nil {
		return fallbackSysFS(class)
	}
	var devices []state.HardwareDevice
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// format: slot "class" "vendor" "device" "rev" "progif"
		parts := parseLSPCI(line)
		if len(parts) < 3 {
			continue
		}
		cls := strings.Trim(parts[1], "\"")
		if !strings.HasPrefix(cls, class) {
			continue
		}
		vendor := strings.Trim(parts[2], "\"")
		model := strings.Trim(parts[3], "\"")

		dev := state.HardwareDevice{
			Model:  lookupName(model, vendor),
			Vendor: vendor,
		}
		devices = append(devices, dev)
	}
	return devices, nil
}

func parseLSPCI(line string) []string {
	var parts []string
	var cur strings.Builder
	inQuote := false
	for _, ch := range line {
		switch {
		case ch == '"':
			inQuote = !inQuote
		case ch == ' ' && !inQuote:
			if cur.Len() > 0 {
				parts = append(parts, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(ch)
		}
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	return parts
}

func fallbackSysFS(class string) ([]state.HardwareDevice, error) {
	// Read from /sys/bus/pci/devices/
	devicesDir := "/sys/bus/pci/devices"
	entries, err := os.ReadDir(devicesDir)
	if err != nil {
		return nil, nil
	}
	var devices []state.HardwareDevice
	for _, e := range entries {
		classPath := filepath.Join(devicesDir, e.Name(), "class")
		data, err := os.ReadFile(classPath)
		if err != nil {
			continue
		}
		cls := strings.TrimSpace(string(data))
		if !strings.HasPrefix(cls, "0x"+class) {
			continue
		}
		vendorPath := filepath.Join(devicesDir, e.Name(), "vendor")
		modelPath := filepath.Join(devicesDir, e.Name(), "device")
		vendor, _ := os.ReadFile(vendorPath)
		model, _ := os.ReadFile(modelPath)
		devices = append(devices, state.HardwareDevice{
			Vendor: strings.TrimSpace(string(vendor)),
			Model:  strings.TrimSpace(string(model)),
		})
	}
	return devices, nil
}

func lookupName(deviceID, vendorID string) string {
	// Try to get human-readable name from lspci
	if runtime.GOOS != "linux" {
		return deviceID
	}
	cmd := exec.Command("lspci", "-d", vendorID+":"+deviceID, "-mm")
	out, err := cmd.Output()
	if err != nil {
		return deviceID
	}
	// output: slot "vendor_name" "device_name" ...
	parts := parseLSPCI(string(out))
	if len(parts) >= 4 {
		return strings.Trim(parts[3], "\"")
	}
	return deviceID
}

func (b *LinuxBackend) detectCPU() *state.CPUInfo {
	if runtime.GOOS != "linux" {
		return nil
	}
	f, err := os.Open("/proc/cpuinfo")
	if err != nil {
		return nil
	}
	defer f.Close()

	info := &state.CPUInfo{}
	scanner := bufio.NewScanner(f)
	var cores, threads int
	modelSeen := false
	for scanner.Scan() {
		line := scanner.Text()
		if !modelSeen && strings.HasPrefix(line, "model name") {
			if parts := strings.SplitN(line, ":", 2); len(parts) == 2 {
				info.Model = strings.TrimSpace(parts[1])
				modelSeen = true
			}
		}
		if strings.HasPrefix(line, "cpu cores") {
			if parts := strings.SplitN(line, ":", 2); len(parts) == 2 {
				cores, _ = strconv.Atoi(strings.TrimSpace(parts[1]))
			}
		}
		if strings.HasPrefix(line, "siblings") {
			if parts := strings.SplitN(line, ":", 2); len(parts) == 2 {
				threads, _ = strconv.Atoi(strings.TrimSpace(parts[1]))
			}
		}
	}
	info.Cores = cores
	info.Threads = threads

	// max MHz from /sys/devices/system/cpu/cpu0/cpufreq/cpuinfo_max_freq
	if maxData, err := os.ReadFile("/sys/devices/system/cpu/cpu0/cpufreq/cpuinfo_max_freq"); err == nil {
		if khz, err := strconv.Atoi(strings.TrimSpace(string(maxData))); err == nil {
			info.MaxMHz = fmt.Sprintf("%.1f", float64(khz)/1000)
		}
	}

	return info
}

func (b *LinuxBackend) detectVM() bool {
	if runtime.GOOS != "linux" {
		return false
	}

	// WSL: /proc/version contains "Microsoft"
	if data, err := os.ReadFile("/proc/version"); err == nil {
		if strings.Contains(strings.ToLower(string(data)), "microsoft") {
			return true
		}
	}

	// DMI product name
	if data, err := os.ReadFile("/sys/devices/virtual/dmi/id/product_name"); err == nil {
		name := strings.ToLower(strings.TrimSpace(string(data)))
		vmIndicators := []string{"vmware", "virtualbox", "qemu", "kvm", "xen",
			"virtual machine", "bochs", "hyper-v", "microsoft vista"}
		for _, ind := range vmIndicators {
			if strings.Contains(name, ind) {
				return true
			}
		}
		// if product_name is empty or garbage like "To be filled", treat as possible VM
	}

	// Hyper-V: /sys/hypervisor/type
	if data, err := os.ReadFile("/sys/hypervisor/type"); err == nil {
		if strings.TrimSpace(string(data)) == "xen" {
			return true
		}
		return true // /sys/hypervisor/ exists → hypervisor
	}

	// /proc/cpuinfo: hypervisor flag
	if data, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		if strings.Contains(string(data), "hypervisor") {
			return true
		}
	}

	return false
}

func (b *LinuxBackend) detectMemory() *state.MemoryInfo {
	if runtime.GOOS != "linux" {
		return nil
	}
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return nil
	}
	defer f.Close()

	info := &state.MemoryInfo{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "MemTotal:") {
			if parts := strings.Fields(line); len(parts) >= 2 {
				info.TotalKB, _ = strconv.ParseInt(parts[1], 10, 64)
			}
		}
		if strings.HasPrefix(line, "MemAvailable:") {
			if parts := strings.Fields(line); len(parts) >= 2 {
				info.AvailKB, _ = strconv.ParseInt(parts[1], 10, 64)
			}
		}
	}
	return info
}
