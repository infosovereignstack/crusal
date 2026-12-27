package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type report struct {
	Action, Name, Desk, Problem, Parent, Life, Rift, Uptime, Ames, Event, Loom, Output string
}

var shipID = regexp.MustCompile("^[a-z]{3}([a-z-]{0,60})$")
var deskID = regexp.MustCompile("^[a-z][a-z0-9-]{0,63}$")
var keysLine = regexp.MustCompile("life=(?:\\[~ )?([0-9.]+).*rift=(?:\\[~ )?([0-9.]+)")
var udpLine = regexp.MustCompile("(?m)^n(?:\\*|[0-9.]+):([0-9]+)$")
var replayLine = regexp.MustCompile("play: events [0-9]+-([0-9]+)")
var loomLine = regexp.MustCompile("loom: mapped ([0-9]+)MB")

func (r *report) metadata(reg string, s ship) {
	r.Uptime = strings.TrimSpace(localOutput("/bin/ps", "-p", strconv.Itoa(s.pid), "-o", "etime="))
	sockets := localOutput("/usr/sbin/lsof", "-nP", "-a", "-p", strconv.Itoa(s.pid), "-iUDP", "-Fn")
	if ports := udpLine.FindAllStringSubmatch(sockets, -1); len(ports) == 1 {
		r.Ames = ports[0][1]
	}
	if s.worker != 0 {
		return
	}
	// Only expose numeric replay and loom fields from the latest local boot.
	logs, _ := filepath.Glob(filepath.Join(filepath.Dir(reg), "ship-logs", s.Name+"-*.log.txt"))
	var latest string
	var mod time.Time
	for _, path := range logs {
		id := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), s.Name+"-"), ".log.txt")
		if len(id) != 16 {
			continue
		}
		if _, err := strconv.ParseUint(id, 16, 64); err != nil {
			continue
		}
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.ModTime().After(mod) {
			latest = path
			mod = info.ModTime()
		}
	}
	file, err := os.Open(latest)
	if err != nil {
		return
	}
	defer file.Close()
	if info, err := file.Stat(); err == nil && info.Mode().IsRegular() {
		if info.Size() > 2<<20 {
			file.Seek(-(2 << 20), io.SeekEnd)
		}
		tail, _ := io.ReadAll(io.LimitReader(file, 2<<20))
		if i := bytes.LastIndex(tail, []byte("boot: home is")); i >= 0 {
			tail = tail[i:]
		}
		if a := replayLine.FindAllSubmatch(tail, -1); len(a) > 0 {
			r.Event = string(a[len(a)-1][1])
		}
		if a := loomLine.FindAllSubmatch(tail, -1); len(a) > 0 {
			r.Loom = string(a[len(a)-1][1])
		}
	}
}

// Only fixed, read-only generators are sent over the verified loopback
// listener. Never forward UI-provided Dojo expressions or access codes.
func inspect(reg, name, desk string, s ship) report {
	r := report{Action: "inspected", Name: name, Desk: desk, Problem: "Start the ship on this Mac and verify its local ports first."}
	if !shipID.MatchString(name) || (desk != "" && !deskID.MatchString(desk)) {
		return r
	}
	if s.Name != name || !s.verified(reg) {
		return r
	}
	if desk == "" {
		r.metadata(reg, s)
	}
	if s.lens == 0 {
		return r
	}
	ctx, cancel := context.WithTimeout(context.Background(), 14*time.Second)
	defer cancel()
	query, closeClient := lensQuery(ctx, s.lens)
	defer closeClient()
	r.Problem = "The ship did not confirm its identity. Retry when its console is idle."
	if query("our") != "~"+name {
		return r
	}
	q := "+vats"
	if desk != "" {
		q += " %" + desk
	}
	output := query(q + ", =verb &")
	if !strings.HasPrefix(output, "%") || !strings.Contains(output, "app status:") {
		r.Problem = "Desk information is unavailable. Retry when the ship’s console is idle."
		return r
	}
	r.Output = output
	r.Problem = ""
	if desk == "" {
		if parent := query("+sponsor"); strings.HasPrefix(parent, "~") && shipID.MatchString(parent[1:]) {
			r.Parent = parent
		}
		if m := keysLine.FindStringSubmatch(query("+keys ~" + name)); len(m) == 3 {
			r.Life = m[1]
			r.Rift = m[2]
		}
	}
	return r
}

func lensQuery(ctx context.Context, port int) (func(string) string, func()) {
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: false}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	query := func(q string) string {
		body, _ := json.Marshal(map[string]any{"source": map[string]string{"dojo": q}, "sink": map[string]any{"stdout": nil}})
		req, _ := http.NewRequestWithContext(ctx, "POST", fmt.Sprintf("http://127.0.0.1:%d", port), bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return ""
		}
		defer resp.Body.Close()
		var txt string
		if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&txt) != nil {
			return ""
		}
		return strings.TrimSpace(txt)
	}
	return query, client.CloseIdleConnections
}
