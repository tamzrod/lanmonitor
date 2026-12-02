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
	errUnit        = errors.New("enter a unit id between 0 and 255")
	errOffset      = errors.New("enter an offset between 0 and 65535")
	errCount       = errors.New("enter a count within the function-code limit")
	errWorkers     = errors.New("workers must be 1, 2, 4, 8 or 16")
	errCommandLine = errors.New("usage: modbus-scanner.exe [--ip <IPv4>]")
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

func parseUnit(text string) (byte, error) {
	v, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || v < 0 || v > 255 {
		return 0, errUnit
	}
	return byte(v), nil
}

func parseOffset(text string) (int, error) {
	v, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || v < 0 || v > 65535 {
		return 0, errOffset
	}
	return v, nil
}

func parseCount(text string, fc byte) (int, error) {
	v, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || v < 1 || v > maxQuantity(fc) {
		return 0, errCount
	}
	return v, nil
}

func parseWorkers(text string) (int, error) {
	v, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return 0, errWorkers
	}
	switch v {
	case 1, 2, 4, 8, 16:
		return v, nil
	default:
		return 0, errWorkers
	}
}

func parsePortRange(firstText, lastText string) (int, int, error) {
	first, err := parsePort(firstText)
	if err != nil {
		return 0, 0, err
	}
	last, err := parsePort(lastText)
	if err != nil {
		return 0, 0, err
	}
	if first > last {
		return 0, 0, errors.New("first port must not exceed last port")
	}
	return first, last, nil
}

// parseCommandLine accepts only the optional --ip option. It never performs
// network activity.
func parseCommandLine(args []string) (string, error) {
	ip := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--ip":
			if i+1 >= len(args) {
				return "", errCommandLine
			}
			i++
			ip = args[i]
		case strings.HasPrefix(arg, "--ip="):
			ip = strings.TrimPrefix(arg, "--ip=")
		case arg == "":
			continue
		default:
			return "", errCommandLine
		}
	}
	if ip == "" {
		return "", nil
	}
	return parseIPv4(ip)
}

func formatHex(data []byte) string {
	if len(data) == 0 {
		return "-"
	}
	parts := make([]string, len(data))
	for i, b := range data {
		parts[i] = fmt.Sprintf("%02X", b)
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

func formatValues(out readOutcome) string {
	if len(out.Values) > 0 {
		parts := make([]string, len(out.Values))
		for i, v := range out.Values {
			parts[i] = fmt.Sprintf("0x%04X", v)
		}
		return strings.Join(parts, " ")
	}
	if len(out.Bits) > 0 {
		parts := make([]string, len(out.Bits))
		for i, b := range out.Bits {
			if b {
				parts[i] = "1"
			} else {
				parts[i] = "0"
			}
		}
		return strings.Join(parts, " ")
	}
	return "-"
}

// formatReadReport is the Scan Test output.
func formatReadReport(out readOutcome) string {
	var b strings.Builder
	fmt.Fprintf(&b, "FC%02d unit %d offset %d count %d\n", out.FC, out.Unit, out.Offset, out.Count)
	status := out.Kind.String()
	if out.Kind == outcomeOK {
		status = "OK"
	}
	if out.Kind == outcomeException || out.Kind == outcomeGateway || out.Kind == outcomeBusy || out.Kind == outcomeUnsupported {
		status = fmt.Sprintf("%s: %s", out.Kind.String(), exceptionText(out.Exception))
	}
	fmt.Fprintf(&b, "%s  %s\n", status, formatDuration(out.Latency))
	if out.Err != nil && out.Kind != outcomeException {
		fmt.Fprintf(&b, "Detail: %s\n", out.Err.Error())
	}
	if len(out.Raw) > 0 {
		fmt.Fprintf(&b, "Raw: %s\n", formatHex(out.Raw))
	}
	if len(out.Values) > 0 || len(out.Bits) > 0 {
		fmt.Fprintf(&b, "Values: %s\n", formatValues(out))
	}
	return strings.TrimRight(b.String(), "\n")
}

// sessionCurrent implements stale-result rejection: a result is applied only
// while its captured session is still the current one.
func sessionCurrent(opSession, current uint64) bool {
	return opSession == current
}

func formatPortSummary(scanned, open, filtered, closed int) string {
	return fmt.Sprintf("Scanned %d ports: %d open, %d filtered, %d closed", scanned, open, filtered, closed)
}

func formatProgress(snap scanSnapshot) string {
	return fmt.Sprintf("%d / %d (%.1f%%)", snap.Terminal, snap.Limit, snap.Progress()*100)
}

func stateDescription(snap scanSnapshot, offset int) string {
	state := snap.StateAt(offset)
	if state != stateValid {
		detail := snap.ErrorAt(offset)
		if detail != "" {
			return fmt.Sprintf("%s: %s", state.String(), detail)
		}
		return state.String()
	}
	value, _ := snap.ValueAt(offset)
	if snap.FC == fcReadCoils || snap.FC == fcReadDiscreteInputs {
		return fmt.Sprintf("valid: %d", value)
	}
	return fmt.Sprintf("valid: %d (0x%04X)", value, value)
}

func hoverText(snap scanSnapshot, offset int, unit byte, fc byte) string {
	text := fmt.Sprintf("Offset %d | FC%02d | Unit %d | %s", offset, fc, unit, snap.StateAt(offset).String())
	if value, ok := snap.ValueAt(offset); ok {
		if fc == fcReadCoils || fc == fcReadDiscreteInputs {
			text += fmt.Sprintf(" | value %d", value)
		} else {
			text += fmt.Sprintf(" | value %d (0x%04X)", value, value)
		}
	}
	if code := snap.ErrorAt(offset); code != "" {
		text += " | " + code
	}
	if stamp := snap.StampAt(offset); stamp > 0 {
		text += " | " + time.Unix(stamp, 0).Format("2006-01-02 15:04:05")
	}
	return text
}
