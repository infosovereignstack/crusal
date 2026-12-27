package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Decode only the fields needed for discovery. Never pass the registry to the webview.
type entry struct {
	Name, Nickname, PierPath, Status      string
	PID, LoopbackPort                     int
	PierSizeBytes                         int64
	RuntimeVersion, ZuseVersion, LoomSize string
}
type ship struct {
	Name, Title, Issue            string
	Port                          int
	Size                          int64
	Runtime, Kelvin, Loom, Folder string
	pid, lens                     int
}

func webPort(body string) int {
	for _, line := range strings.Split(body, "\n") {
		f := strings.Fields(line)
		if len(f) != 3 || f[1] != "insecure" || f[2] != "public" {
			continue
		}
		if p, e := strconv.Atoi(f[0]); e == nil && p > 0 && p <= 65535 && (p < 12321 || p > 12326) {
			return p
		}
	}
	return 0
}

// Ask for Orraah's PIDs directly. A process name filter can hide a legitimate
// listener, and a process name alone cannot establish ownership.
func processTable(records []entry) (string, string) {
	var ids []string
	for _, r := range records {
		if r.Status == "running" && r.PID > 0 {
			ids = append(ids, strconv.Itoa(r.PID))
		}
	}
	if len(ids) == 0 {
		return "", ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", "-p", strings.Join(ids, ","), "-FpfntTDi").Output()
	if ctx.Err() != nil {
		return "", "The Mac took too long to report open ports. Refresh ships to try again."
	}
	// lsof exits 1 if any requested PID is absent. Check each PID independently.
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return "", "Crusal could not run lsof to check local ports. Quit and reopen Crusal."
	}
	return string(out), ""
}

// Require both the pier's executable and its listening socket on the same PID.
func listenerIssue(s entry, port int, table string) string {
	// Vere hard-links .run to .bin/live/vere-… . macOS may report either
	// name, even for the same running process. Compare the executable's
	// device and inode from lsof with the current .run on disk.
	var run syscall.Stat_t
	err := syscall.Lstat(filepath.Join(s.PierPath, ".run"), &run)
	if errors.Is(err, os.ErrPermission) {
		return permissionIssue
	}
	if err != nil || run.Mode&syscall.S_IFMT != syscall.S_IFREG {
		return "Crusal can’t find a regular .run file in this pier. Check the pier in Orraah and refresh."
	}

	var match, seen, binary, listener bool
	var fd, name, kind string
	var deviceOK, inodeOK, listening bool
	finish := func() {
		if !match {
			return
		}
		if fd == "txt" && kind == "REG" && deviceOK && inodeOK {
			binary = true
		}
		if kind == "IPv4" && listening && (name == fmt.Sprint("*:", port) || name == fmt.Sprint("127.0.0.1:", port)) {
			listener = true
		}
	}
	for _, l := range strings.Split(table, "\n") {
		if len(l) < 2 {
			continue
		}
		if l[0] == 'p' || l[0] == 'f' {
			finish()
			fd, name, kind = "", "", ""
			deviceOK, inodeOK, listening = false, false, false
			if l[0] == 'p' {
				match = l[1:] == strconv.Itoa(s.PID)
				seen = seen || match
			} else {
				fd = l[1:]
			}
			continue
		}
		if !match || fd == "" {
			continue
		}
		switch l[0] {
		case 't':
			kind = l[1:]
		case 'D':
			dev, err := strconv.ParseUint(l[1:], 0, 64)
			deviceOK = err == nil && dev == uint64(uint32(run.Dev))
		case 'i':
			ino, err := strconv.ParseUint(l[1:], 10, 64)
			inodeOK = err == nil && ino == run.Ino
		case 'n':
			name = l[1:]
		case 'T':
			if l == "TST=LISTEN" {
				listening = true
			}
		}
	}
	finish()
	switch {
	case !seen:
		return "Crusal can’t see the process recorded by Orraah. Check that both apps use the same Mac account, then restart the ship in Orraah and refresh."
	case !binary:
		return "The running executable doesn’t match this pier’s .run file. Restart the ship in Orraah, wait for Landscape to load, then refresh."
	case !listener:
		return fmt.Sprintf("The ship process has no verified IPv4 listener on port %d. Wait for Landscape to load in Orraah, then refresh.", port)
	}
	return ""
}

func checkPort(r entry, id, table, tableIssue string) (int, string) {
	if r.Status != "running" {
		return 0, "Orraah hasn’t marked this ship as running. Start it on this Mac, then refresh."
	}
	if r.PID <= 0 {
		return 0, "Orraah hasn’t recorded a process ID. Wait for the ship to start, then refresh."
	}
	if id == "" || !filepath.IsAbs(r.PierPath) || strings.TrimPrefix(filepath.Base(r.PierPath), "~") != id {
		return 0, "The pier folder in Orraah doesn’t match the ship name. Check the selected pier in Orraah."
	}
	path, err := filepath.EvalSymlinks(r.PierPath)
	if errors.Is(err, os.ErrPermission) {
		return 0, permissionIssue
	}
	if err != nil {
		return 0, "Crusal can’t find the pier. Check the folder and any external drive in Orraah."
	}
	if strings.TrimPrefix(filepath.Base(path), "~") != id {
		return 0, "The linked pier folder doesn’t match the ship name. Check the pier in Orraah."
	}
	r.PierPath = path
	data, err := os.ReadFile(filepath.Join(path, ".http.ports"))
	if errors.Is(err, os.ErrPermission) {
		return 0, permissionIssue
	}
	if err != nil {
		return 0, "Crusal can’t read the pier’s .http.ports file. Wait for Landscape to load in Orraah, then refresh."
	}
	port := webPort(string(data))
	if port == 0 {
		return 0, "The pier’s .http.ports file lists no usable public HTTP port. Check how Orraah started the ship."
	}
	if tableIssue != "" {
		return 0, tableIssue
	}
	if issue := listenerIssue(r, port, table); issue != "" {
		return 0, issue
	}
	return port, ""
}

const permissionIssue = "macOS denied access to the pier. Check Crusal under System Settings → Privacy & Security → Files and Folders, then reopen Crusal."

func discover(path string) ([]ship, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, errors.New("Cannot read the Orraah registry. Open Orraah on this Mac and refresh.")
	}
	var records []entry
	if json.Unmarshal(b, &records) != nil {
		return nil, errors.New("Cannot parse Orraah’s registry. Refresh when it finishes saving.")
	}
	table, tableIssue := processTable(records)
	list := []ship{}
	for _, r := range records {
		id := strings.TrimPrefix(r.Name, "~")
		item := ship{Name: id, Title: r.Nickname, Size: r.PierSizeBytes, Runtime: r.RuntimeVersion, Kelvin: r.ZuseVersion, Loom: r.LoomSize, Folder: filepath.Base(r.PierPath)}
		if item.Title == "" {
			item.Title = "~" + id
		}
		item.Port, item.Issue = checkPort(r, id, table, tableIssue)
		if item.Port > 0 {
			item.pid = r.PID
			if r.LoopbackPort > 0 && r.LoopbackPort <= 65535 && listenerIssue(r, r.LoopbackPort, table) == "" {
				data, _ := os.ReadFile(filepath.Join(r.PierPath, ".http.ports"))
				for _, line := range strings.Split(string(data), "\n") {
					if strings.Join(strings.Fields(line), " ") == fmt.Sprint(r.LoopbackPort, " insecure loopback") {
						item.lens = r.LoopbackPort
					}
				}
			}
		}
		list = append(list, item)
	}
	return list, nil
}

func addresses() []string {
	ips := []string{}
	interfaces, _ := net.Interfaces()
	for _, i := range interfaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || !strings.HasPrefix(i.Name, "en") {
			continue
		}
		list, _ := i.Addrs()
		for _, addr := range list {
			ip, _, _ := net.ParseCIDR(addr.String())
			if ip.To4() != nil && ip.IsPrivate() {
				ips = append(ips, ip.String())
			}
		}
	}
	return ips
}
