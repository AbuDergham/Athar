package launch

import (
	"bytes"
	"os"
	"strconv"
)

// processStart returns the start time of a running process: field 22 of
// /proc/<pid>/stat, in clock ticks since boot. Claude Code records the same
// number as procStart on Linux. A zombie counts as gone.
func processStart(pid uint32) (uint64, bool) {
	data, err := os.ReadFile("/proc/" + strconv.FormatUint(uint64(pid), 10) + "/stat")
	if err != nil {
		return 0, false
	}
	return parseProcStat(data)
}

// parseProcStat reads the start time from a /proc/<pid>/stat line. The
// program name (field 2) is in parentheses and may itself hold spaces and
// parentheses, so fields are counted from the last ')'.
func parseProcStat(data []byte) (uint64, bool) {
	i := bytes.LastIndexByte(data, ')')
	if i < 0 {
		return 0, false
	}
	f := bytes.Fields(data[i+1:]) // f[0] is field 3 (state), f[19] field 22
	if len(f) < 20 {
		return 0, false
	}
	switch f[0][0] {
	case 'Z', 'X', 'x':
		return 0, false
	}
	v, err := strconv.ParseUint(string(f[19]), 10, 64)
	return v, err == nil && v > 0
}
