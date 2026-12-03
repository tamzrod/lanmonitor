package main

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

var (
	errIPv4        = errors.New("enter a valid unicast IPv4 address")
	errPort        = errors.New("enter a port between 1 and 65535")
	errCommandLine = errors.New("usage: HuaweiDeviceExplorer.exe [--ip <IPv4>] [--port <1-65535>]")
)

// parseIPv4 accepts a unicast IPv4 address and returns its canonical form.
func parseIPv4(text string) (string, error) {
	text = strings.TrimSpace(text)
	ip := net.ParseIP(text)
	if ip == nil {
		return "", errIPv4
	}
	v4 := ip.To4()
	if v4 == nil {
		return "", errIPv4
	}
	if v4[0] == 0 || v4[0] >= 224 {
		return "", errIPv4
	}
	if v4[0] == 255 && v4[1] == 255 && v4[2] == 255 && v4[3] == 255 {
		return "", errIPv4
	}
	return v4.String(), nil
}

func parsePort(text string) (int, error) {
	v, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || v < 1 || v > 65535 {
		return 0, errPort
	}
	return v, nil
}

// parseCommandLine accepts only optional --ip and --port prefill options. It
// performs no network activity.
func parseCommandLine(args []string) (string, int, error) {
	ip := ""
	port := defaultPort
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--ip":
			if i+1 >= len(args) {
				return "", 0, errCommandLine
			}
			i++
			ip = args[i]
		case strings.HasPrefix(arg, "--ip="):
			ip = strings.TrimPrefix(arg, "--ip=")
		case arg == "--port":
			if i+1 >= len(args) {
				return "", 0, errCommandLine
			}
			i++
			p, err := parsePort(args[i])
			if err != nil {
				return "", 0, err
			}
			port = p
		case strings.HasPrefix(arg, "--port="):
			p, err := parsePort(strings.TrimPrefix(arg, "--port="))
			if err != nil {
				return "", 0, err
			}
			port = p
		case arg == "":
			continue
		default:
			return "", 0, errCommandLine
		}
	}
	if ip == "" {
		return "", port, nil
	}
	canonical, err := parseIPv4(ip)
	if err != nil {
		return "", 0, err
	}
	return canonical, port, nil
}

func hexCompact(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	var b strings.Builder
	for _, v := range data {
		fmt.Fprintf(&b, "%02X", v)
	}
	return b.String()
}

func formatHex(data []byte) string {
	if len(data) == 0 {
		return "-"
	}
	parts := make([]string, len(data))
	for i, v := range data {
		parts[i] = fmt.Sprintf("%02X", v)
	}
	return strings.Join(parts, " ")
}

func formatDuration(d time.Duration) string {
	if d <= 0 {
		return "-"
	}
	if d < time.Millisecond {
		return fmt.Sprintf("%.0f us", float64(d)/float64(time.Microsecond))
	}
	return fmt.Sprintf("%.2f ms", float64(d)/float64(time.Millisecond))
}

func formatTimestamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04:05")
}

func formatProgress(p Progress) string {
	if p.Total > 0 {
		return fmt.Sprintf("%d / %d (%.1f%%)", p.Done, p.Total, float64(p.Done)/float64(p.Total)*100)
	}
	return p.Message
}

func intPtrText(v *int) string {
	if v == nil {
		return ""
	}
	return strconv.Itoa(*v)
}

func boolText(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func rawObjectsText(objects map[byte][]byte) string {
	if len(objects) == 0 {
		return ""
	}
	keys := make([]int, 0, len(objects))
	for id := range objects {
		keys = append(keys, int(id))
	}
	sortInts(keys)
	parts := make([]string, 0, len(keys))
	for _, id := range keys {
		parts = append(parts, fmt.Sprintf("%02X=%s", id, hexCompact(objects[byte(id)])))
	}
	return strings.Join(parts, ";")
}

func rawMetadataText(blocks map[int][]uint16) string {
	if len(blocks) == 0 {
		return ""
	}
	keys := make([]int, 0, len(blocks))
	for address := range blocks {
		keys = append(keys, address)
	}
	sortInts(keys)
	parts := make([]string, 0, len(keys))
	for _, address := range keys {
		parts = append(parts, fmt.Sprintf("%d=%s", address, snHex(blocks[address])))
	}
	return strings.Join(parts, ";")
}

func joinNotes(notes []string) string {
	return strings.Join(notes, " | ")
}

func sortInts(values []int) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

// sessionCurrent implements stale-result rejection: a result is applied only
// while its captured session is still the current one.
func sessionCurrent(opSession, current uint64) bool {
	return opSession == current
}
