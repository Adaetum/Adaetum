package inspect

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

func smbios(kind byte, size uint16, extended uint32) []byte {
	out := make([]byte, 0x28)
	out[0], out[1], out[0x12] = kind, byte(len(out)), 0x1a
	binary.LittleEndian.PutUint16(out[0x0c:], size)
	binary.LittleEndian.PutUint32(out[0x1c:], extended)
	return append(out, "slot\x00maker\x00\x00"...)
}

func TestMemorySticksComeFromTheFirmwareTable(t *testing.T) {
	const gibibyte = 1 << 30
	table := slices.Concat(smbios(1, 1024, 0), smbios(17, 16384, 0), smbios(17, 0, 0), smbios(17, 0xffff, 0),
		smbios(17, 0x8000|4096, 0), smbios(17, 0x7fff, 65536), smbios(127, 0, 0))
	if got, want := memorySticks(table), []Stick{{16 * gibibyte, "DDR4"}, {64 * gibibyte, "DDR4"}}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	for cut := range table {
		memorySticks(table[:cut]) // must not panic
	}
}

func TestLoadTellsCoresNotThreadsAndTheSticks(t *testing.T) {
	now, busy, sticks := time.Unix(0, 0), [4]int{}, smbios(17, 4096, 0)
	meter := &LoadMeter{Now: func() time.Time { return now }, ReadFile: func(path string) ([]byte, error) {
		switch path {
		case "/proc/meminfo":
			return []byte("MemTotal: 4000000 kB\nMemAvailable: 1000000 kB\n"), nil
		case "/proc/stat":
			out, passed := "", int(now.Unix())*100
			all := 0
			for i, used := range busy {
				out += fmt.Sprintf("cpu%d %d 0 0 %d 0 0 0 0 0 0\n", i, used, passed-used)
				all += used
			}
			return []byte(fmt.Sprintf("cpu  %d 0 0 %d 0 0 0 0 0 0\n", all, passed*4-all) + out + "intr 5\n"), nil
		case "/proc/cpuinfo":
			return []byte("processor	: 0\nmodel name	: Intel(R) Xeon(R) Gold 6248 CPU @ 2.50GHz\n"), nil
		case "/sys/firmware/dmi/tables/DMI":
			return sticks, nil
		}
		// Four threads on two cores: 0 and 2, 1 and 3.
		for i, siblings := range []string{"0,2\n", "1,3\n", "0,2\n", "1,3\n"} {
			if path == fmt.Sprintf("/sys/devices/system/cpu/cpu%d/topology/thread_siblings_list", i) {
				return []byte(siblings), nil
			}
			if path == fmt.Sprintf("/sys/devices/system/cpu/cpu%d/topology/physical_package_id", i) {
				return fmt.Appendln(nil, i%2), nil
			}
		}
		return nil, errors.New("no such file " + path)
	}}
	meter.Read()
	now = now.Add(time.Second)
	busy = [4]int{100, 10, 50, 10}
	got, ok := meter.Read()
	if !ok || !slices.Equal(got.Cores, []Core{{0, 0.75}, {1, 0.1}}) || got.Model != "Intel Xeon Gold 6248" || !slices.Equal(got.Sticks, []Stick{{4 << 30, "DDR4"}}) {
		t.Errorf("%+v", got)
	}

	other := &LoadMeter{Now: meter.Now, ReadFile: meter.ReadFile}
	sticks = smbios(17, 1024, 0)
	if got := other.readSticks(4 << 30); got != nil {
		t.Errorf("believed sticks smaller than the memory there is: %v", got)
	}
}
