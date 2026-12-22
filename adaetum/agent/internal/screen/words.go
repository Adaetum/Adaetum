package screen

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

func count(n int) string { return strconv.Itoa(n) }

func plural(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return count(n) + " " + one + "s"
}

// joined joins what is not empty.
func joined(between string, values ...string) string {
	var out []string
	for _, value := range values {
		if value != "" {
			out = append(out, value)
		}
	}
	return strings.Join(out, between)
}

func duration(d time.Duration) string {
	minutes := int(max(d, 0).Minutes())
	switch hours := minutes / 60; {
	case hours >= 24:
		return fmt.Sprintf("%dd %dh", hours/24, hours%24)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, minutes%60)
	case minutes > 0:
		return fmt.Sprintf("%dm", minutes)
	}
	return fmt.Sprintf("%ds", int(max(d, 0).Seconds()))
}

// stopwatch is a running time to the second. Both ends lose their fraction first, so it moves
// together with the clock beside it.
func stopwatch(from, to time.Time) string {
	seconds := max(to.Unix()-from.Unix(), 0)
	switch hours, minutes := seconds/3600, seconds/60%60; {
	case hours > 0:
		return fmt.Sprintf("%dh %02dm %02ds", hours, minutes, seconds%60)
	case minutes > 0:
		return fmt.Sprintf("%dm %02ds", minutes, seconds%60)
	}
	return fmt.Sprintf("%ds", seconds)
}

func size(bytes float64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	unit := 0
	for bytes >= 1024 && unit < len(units)-1 {
		bytes /= 1024
		unit++
	}
	if bytes >= 10 || unit == 0 {
		return fmt.Sprintf("%.0f %s", bytes, units[unit])
	}
	return fmt.Sprintf("%.1f %s", bytes, units[unit])
}

func fraction(part, whole float64) float64 {
	if whole <= 0 {
		return 0
	}
	return part / whole
}

func percent(fraction float64) string { return fmt.Sprintf("%.0f%%", math.Round(fraction*100)) }

// usage is one bar. Its percentage is written out: a color alone says nothing to someone who
// can't tell the colors apart.
func usage(label string, used, total float64, bytes bool) meter {
	full := fraction(used, total)
	out := meter{Label: label, Detail: percent(full), Tone: "green", Percent: int(math.Round(min(max(full, 0), 1) * 100))}
	if bytes {
		out.Detail += " · " + size(used) + " of " + size(total)
	}
	if full >= 0.9 {
		out.Tone = "red"
	} else if full >= 0.75 {
		out.Tone = "amber"
	}
	return out
}
