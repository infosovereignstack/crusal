package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// One point per minute for the first day, then one per 15 minutes.
// Unknown process counters are negative so they don't turn into false zeros.
type sample struct {
	At, Size int64
	CPU      float64
	Packets  int64
}
type history map[string][]sample

func loadHistory(dir string) history {
	var h history
	data, err := os.ReadFile(filepath.Join(dir, "statistics.json"))
	if err != nil || json.Unmarshal(data, &h) != nil || h == nil {
		return history{}
	}
	return h
}
func (h history) save(dir string) {
	data, err := json.Marshal(h)
	file := filepath.Join(dir, "statistics.json")
	if err == nil && os.WriteFile(file+".tmp", data, 0600) == nil {
		_ = os.Rename(file+".tmp", file)
	}
}
func (h history) record(rows map[string]sample, now int64) {
	for name, v := range rows {
		v.At = now
		h[name] = append(h[name], v)
	}
	for name, points := range h {
		out := points[:0]
		for _, p := range points {
			age := now - p.At
			if age < 0 || age > 30*86400 {
				continue
			}
			period := int64(60)
			if age > 86400 {
				period = 900
			}
			if n := len(out); n > 0 && out[n-1].At/period == p.At/period {
				out[n-1] = p
			} else {
				out = append(out, p)
			}
		}
		if len(out) > 0 {
			h[name] = out
		} else {
			delete(h, name)
		}
	}
}
func (h history) view(span, now int64) history {
	if span <= 0 {
		return nil
	}
	out := history{}
	for name, points := range h {
		var bucket int64
		for _, p := range points {
			if p.At < now-span || p.At > now {
				continue
			}
			b := (p.At - now + span) * 150 / span
			n := len(out[name])
			if n > 1 && b == bucket {
				out[name][n-1] = p
			} else {
				out[name] = append(out[name], p)
			}
			bucket = b
		}
	}
	return out
}

func localOutput(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	data, _ := cmd.Output()
	return string(data)
}

func packetCounts(csv string) map[int]int64 {
	out := map[int]int64{}
	in, send := -1, -1
	for _, line := range strings.Split(csv, "\n") {
		cols := strings.Split(line, ",")
		if len(cols) < 3 {
			continue
		}
		for i, col := range cols {
			switch strings.TrimSpace(col) {
			case "packets_in":
				in = i
			case "packets_out":
				send = i
			}
		}
		if in < 0 || send < 0 || in >= len(cols) || send >= len(cols) {
			continue
		}
		name := strings.TrimSpace(cols[0])
		pid, e := strconv.Atoi(name[strings.LastIndex(name, ".")+1:])
		rx, e1 := strconv.ParseInt(strings.TrimSpace(cols[in]), 10, 64)
		tx, e2 := strconv.ParseInt(strings.TrimSpace(cols[send]), 10, 64)
		if e == nil && e1 == nil && e2 == nil {
			out[pid] = rx + tx
		}
	}
	return out
}
func sampleShips(ships []ship) map[string]sample {
	rows := map[string]sample{}
	names := map[int]string{}
	ids := []string{}
	args := []string{"-P", "-n", "-x", "-L", "1", "-J", "packets_in,packets_out"}
	for _, s := range ships {
		rows[s.Name] = sample{Size: s.Size, CPU: -1, Packets: -1}
		if s.pid <= 0 {
			continue
		}
		names[s.pid] = s.Name
		pid := strconv.Itoa(s.pid)
		ids = append(ids, pid)
		args = append(args, "-p", pid)
	}
	if len(ids) == 0 {
		return rows
	}
	// Include the Vere worker process in CPU usage.
	cpu := map[int]float64{}
	for _, line := range strings.Split(localOutput("/bin/ps", "-axo", "pid=,ppid=,%cpu="), "\n") {
		f := strings.Fields(line)
		if len(f) != 3 {
			continue
		}
		pid, _ := strconv.Atoi(f[0])
		if _, ok := names[pid]; !ok {
			pid, _ = strconv.Atoi(f[1])
		}
		if _, ok := names[pid]; !ok {
			continue
		}
		if v, e := strconv.ParseFloat(f[2], 64); e == nil {
			cpu[pid] += v
		}
	}
	packets := packetCounts(localOutput("/usr/bin/nettop", args...))
	for pid, name := range names {
		s := rows[name]
		if v, ok := cpu[pid]; ok {
			s.CPU = v
		}
		if v, ok := packets[pid]; ok {
			s.Packets = v
		}
		rows[name] = s
	}
	return rows
}
