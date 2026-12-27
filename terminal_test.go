package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTerminalOwnership(t *testing.T) {
	root := filepath.Join(t.TempDir(), "a custom pier")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(root, ".vere.lock")
	if err := os.WriteFile(lock, []byte("77\n22\n\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".http.ports"), []byte("12327 insecure loopback\n18765 insecure public\n"), 0600); err != nil {
		t.Fatal(err)
	}
	binary := "ftxt\ntREG\nD0x1\ni200\nn/bin/urbit\n"
	table := "p20\nR1\n" + binary + "f4\ntIPv4\nn*:18765\nTST=LISTEN\nf5\ntIPv4\nn127.0.0.1:12327\nTST=LISTEN\n" +
		"p22\nR20\n" + binary + strings.Replace(executableRecord(t, lock), "ftxt", "f10", 1) + "f12\ntREG\nn" + root + "/.urb/log/epoch/data.mdb\n"
	list := terminalCandidates(parseProcesses(table))
	if len(list) != 1 || list[0].Port != 18765 || list[0].lens != 12327 || list[0].worker != 22 || list[0].pid != 20 {
		t.Fatal("missing verified pier")
	}
	buf, _ := json.Marshal(list)
	if strings.Contains(string(buf), root) || strings.Contains(string(buf), "12327") {
		t.Fatal("private process details sent to webview")
	}
	for _, change := range [][2]string{
		{"R20", "R19"}, {"i200", "i201"}, {"*:18765", "*:18766"}, {"TST=LISTEN", "TST=ESTABLISHED"},
		{"127.0.0.1:12327", "*:12327"}, {".urb/log", "elsewhere"}, {"f4", "p99\nf4"},
		{"f10\ntREG", "f10\ntDIR"},
	} {
		if len(terminalCandidates(parseProcesses(strings.Replace(table, change[0], change[1], 1)))) != 0 {
			t.Errorf("accepted wrong %s", change[0])
		}
	}
	if err := os.WriteFile(lock, []byte("22\n23\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if len(terminalCandidates(parseProcesses(table))) != 0 {
		t.Fatal("accepted obsolete pid")
	}
	if err := os.Rename(lock, lock+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lock, []byte("22\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if len(terminalCandidates(parseProcesses(table))) != 0 {
		t.Fatal("accepted replacement lock")
	}
}

func TestTerminalMerge(t *testing.T) {
	var queries atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct{ Source struct{ Dojo string } }
		if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&payload) != nil || payload.Source.Dojo != "our" {
			t.Error("unexpected query")
		}
		queries.Add(1)
		fmt.Fprint(w, "\"~zod\"")
	}))
	defer server.Close()
	s := ship{pid: 12, worker: 13, root: "/custom", Port: 8080, lens: server.Listener.Addr().(*net.TCPAddr).Port, Source: "Terminal"}
	candidates := []ship{s}
	list := mergeLocal(nil, nil, candidates)
	if len(list) != 1 || list[0].Name != "zod" || list[0].Title != "~zod" {
		t.Fatal("wrong identity")
	}
	old := ship{Name: "zod", Title: "Garden", root: s.root}
	list = mergeLocal([]ship{old}, list, candidates)
	if len(list) != 1 || list[0].Title != "Garden" || list[0].Port != s.Port {
		t.Fatal("stale entry")
	}
	old.pid = s.pid
	old.Port = s.Port
	if merged := mergeLocal([]ship{old}, nil, candidates); len(merged) != 1 || merged[0] != old || queries.Load() != 1 {
		t.Fatal("unnecessary repeat query or duplicated ship")
	}
	s.worker++
	if list[0].sameProcess(s) {
		t.Fatal("worker restart went unnoticed")
	}
	s.pid++
	s.root = "/another"
	s.Port++
	list = mergeLocal(list, nil, []ship{s})
	if len(list) != 1 || list[0].Port != 0 || list[0].Issue == "" {
		t.Fatal("duplicate identity routed")
	}
}

func TestMissingRegistry(t *testing.T) {
	dir := t.TempDir()
	a, err := newApp(dir, filepath.Join(dir, "absent"))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.refresh(); err != nil || len(a.ships) != 0 {
		t.Fatal("Orraah should be optional")
	}
	if a.choosePier(dir) == nil {
		t.Fatal("accepted empty folder")
	}
}
