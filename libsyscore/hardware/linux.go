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

	"codeberg.org/flmp/sysmanager/libsyscore/state"
)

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
		GPU:     gpu,
		Network: net,
		Audio:   audio,
		CPU:     cpu,
		Memory:  mem,
	}, nil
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
