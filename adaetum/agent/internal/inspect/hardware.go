package inspect

import (
	"encoding/binary"
	"strconv"
	"strings"
)

// Core is one core of a processor.
type Core struct {
	// Socket says which processor it is on, for machines with several.
	Socket int
	// Share is how much of it is in use, from 0 to 1.
	Share float64
}

// Stick is one memory stick.
type Stick struct {
	Bytes uint64
	// Type is its kind, such as DDR5, or empty if the machine gives none or an unusual one.
	Type string
}

// The kinds of memory a server of the last fifteen years has, by their number in the table.
var stickTypes = map[byte]string{0x18: "DDR3", 0x1a: "DDR4", 0x1e: "LPDDR4", 0x22: "DDR5", 0x23: "LPDDR5"}

// memorySticks lists the memory sticks in this machine, slot by slot,
// from the table the firmware leaves for the kernel (SMBIOS, structure type 17). Empty slots
// are left out. A table that ends early or makes no sense gives what was read before that.
func memorySticks(table []byte) []Stick {
	const mebibyte = 1 << 20
	var sticks []Stick
	for len(table) >= 4 {
		kind, length := table[0], int(table[1])
		if length < 4 || length > len(table) {
			break
		}
		if fields := table[:length]; kind == 17 && length >= 0x0e {
			var bytes uint64
			// With the top bit set the size is in KiB. That is a flash chip, not a stick.
			switch size := binary.LittleEndian.Uint16(fields[0x0c:]); {
			case size == 0x7fff && length >= 0x20: // too large for this field
				bytes = uint64(binary.LittleEndian.Uint32(fields[0x1c:])&0x7fffffff) * mebibyte
			case size > 0 && size < 0x7fff:
				bytes = uint64(size) * mebibyte
			}
			if bytes > 0 {
				stick := Stick{Bytes: bytes}
				if length > 0x12 {
					stick.Type = stickTypes[fields[0x12]]
				}
				sticks = append(sticks, stick)
			}
		}
		// The structure's texts follow it, up to two zero bytes.
		end := strings.Index(string(table[length:]), "\x00\x00")
		if end < 0 {
			break
		}
		table = table[length+end+2:]
	}
	return sticks
}

// readSticks remembers what it read: sticks only change when the amount of memory does.
func (m *LoadMeter) readSticks(total uint64) []Stick {
	if m.sticksFor != total {
		m.sticksFor, m.sticks = total, nil
		if table, err := m.ReadFile("/sys/firmware/dmi/tables/DMI"); err == nil {
			m.sticks = memorySticks(table)
		}
		var installed uint64
		for _, stick := range m.sticks {
			installed += stick.Bytes
		}
		// Some virtual machines describe other memory than they have.
		if installed < total {
			m.sticks = nil
		}
	}
	return m.sticks
}

// coreID tells cores apart: by the threads that run on it, and by its processor.
type coreID struct {
	threads string
	socket  int
}

// coreTime is the processor time of one core.
type coreTime struct {
	id          coreID
	busy, total uint64
}

// readCores adds up the lines of /proc/stat per core. A core that runs two threads has two
// lines there, and counting those would show twice the cores the machine has.
func (m *LoadMeter) readCores(stat string) []coreTime {
	var cores []coreTime
	place := map[coreID]int{}
	if m.coreOf == nil {
		m.coreOf = map[string]coreID{}
		if info, err := m.ReadFile("/proc/cpuinfo"); err == nil {
			m.model = processorModel(string(info))
		}
	}
	for _, line := range strings.Split(stat, "\n") {
		thread, _, _ := strings.Cut(line, " ")
		if !strings.HasPrefix(thread, "cpu") || thread == "cpu" {
			continue
		}
		busy, total, err := parseCPUTime(line)
		if err != nil {
			return nil
		}
		id, known := m.coreOf[thread]
		if !known {
			id.threads = thread
			topology := "/sys/devices/system/cpu/" + thread + "/topology/"
			if siblings, err := m.ReadFile(topology + "thread_siblings_list"); err == nil {
				id.threads = strings.TrimSpace(string(siblings))
			}
			if socket, err := m.ReadFile(topology + "physical_package_id"); err == nil {
				id.socket, _ = strconv.Atoi(strings.TrimSpace(string(socket)))
			}
			m.coreOf[thread] = id
		}
		at, seen := place[id]
		if !seen {
			at = len(cores)
			place[id] = at
			cores = append(cores, coreTime{id: id})
		}
		cores[at].busy += busy
		cores[at].total += total
	}
	return cores
}

// processorModel is the name in /proc/cpuinfo without the marks and the speed makers put in it.
func processorModel(info string) string {
	for _, line := range strings.Split(info, "\n") {
		key, name, found := strings.Cut(line, ":")
		if !found || strings.TrimSpace(key) != "model name" {
			continue
		}
		name, _, _ = strings.Cut(name, "@")
		name = strings.NewReplacer("(R)", "", "(TM)", "", "(tm)", "", " CPU", "", " Processor", "").Replace(name)
		var words []string
		for _, word := range strings.Fields(name) {
			if !strings.HasSuffix(word, "-Core") { // "16-Core": the drawing shows them
				words = append(words, word)
			}
		}
		return strings.Join(words, " ")
	}
	return ""
}

// coreShares is how busy each core was between two readings, or nil if they don't match.
func coreShares(before, now []coreTime) []Core {
	if len(before) != len(now) {
		return nil
	}
	shares := make([]Core, len(now))
	for i, core := range now {
		old := before[i]
		if core.id != old.id {
			return nil
		}
		shares[i].Socket = core.id.socket
		// The kernel may count a little back; a core can also have had no time at all.
		if core.total > old.total && core.busy > old.busy {
			shares[i].Share = min(float64(core.busy-old.busy)/float64(core.total-old.total), 1)
		}
	}
	return shares
}
