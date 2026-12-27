package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type openFile struct {
	fd, kind, name string
	dev, ino       uint64
	listening      bool
}
type localProcess struct {
	pid, parent int
	files       []openFile
}

// Each file has its own device, inode and socket state. Never combine fields
// from different descriptors or from different processes.
func parseProcesses(table string) map[int]*localProcess {
	result := map[int]*localProcess{}
	var p *localProcess
	var f *openFile
	for _, line := range strings.Split(table, "\n") {
		if len(line) < 2 {
			continue
		}
		v := line[1:]
		switch line[0] {
		case 'p':
			pid, _ := strconv.Atoi(v)
			p = &localProcess{pid: pid}
			if pid > 0 {
				result[pid] = p
			}
			f = nil
		case 'R':
			if p != nil {
				p.parent, _ = strconv.Atoi(v)
			}
		case 'f':
			if p != nil {
				p.files = append(p.files, openFile{fd: v})
				f = &p.files[len(p.files)-1]
			}
		default:
			if f == nil {
				continue
			}
			switch line[0] {
			case 't':
				f.kind = v
			case 'n':
				f.name = v
			case 'D':
				f.dev, _ = strconv.ParseUint(v, 0, 64)
			case 'i':
				f.ino, _ = strconv.ParseUint(v, 10, 64)
			case 'T':
				if v == "ST=LISTEN" {
					f.listening = true
				}
			}
		}
	}
	return result
}

func (f openFile) matches(st *syscall.Stat_t) bool {
	return f.kind == "REG" && f.ino != 0 && f.ino == st.Ino && f.dev == uint64(uint32(st.Dev))
}
func (p *localProcess) listens(port int, localOnly bool) bool {
	if port < 1 || port > 65535 {
		return false
	}
	for _, f := range p.files {
		if f.kind == "IPv4" && f.listening && (f.name == fmt.Sprint("127.0.0.1:", port) || (!localOnly && f.name == fmt.Sprint("*:", port))) {
			return true
		}
	}
	return false
}
func (p *localProcess) executable() openFile {
	for _, f := range p.files {
		if f.fd == "txt" && f.kind == "REG" {
			return f
		}
	}
	return openFile{}
}

// Only inspect processes belonging to this login. Target PID pairs for
// rechecks and for user-selected piers with a renamed Vere executable.
func localProcesses(ids ...int) (map[int]*localProcess, string) {
	args := []string{"-a", "-u", strconv.Itoa(os.Getuid())}
	if len(ids) == 0 {
		args = append(args, "-c", "urbit", "-c", "vere", "-c", ".run")
	} else {
		var list []string
		for _, id := range ids {
			if id <= 1 {
				return nil, "Invalid ship process."
			}
			list = append(list, strconv.Itoa(id))
		}
		args = append(args, "-p", strings.Join(list, ","))
	}
	table, issue := lsofTable(args...)
	return parseProcesses(table), issue
}

func pierFile(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > 65536 {
		return "", errors.New("Invalid pier metadata.")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return "", errors.New("Pier metadata changed.")
	}
	b, err := io.ReadAll(io.LimitReader(f, 65537))
	if len(b) > 65536 {
		return "", errors.New("Invalid pier metadata.")
	}
	return string(b), err
}

func lockPID(path string) int {
	data, err := pierFile(filepath.Join(path, ".vere.lock"))
	// Vere can leave earlier IDs and blank lines in the lock file.
	fields := strings.Fields(data)
	if err != nil || len(fields) == 0 {
		return 0
	}
	pid, _ := strconv.Atoi(fields[len(fields)-1])
	return pid
}

func terminalCandidates(processes map[int]*localProcess) []ship {
	var result []ship
	for _, worker := range processes {
		host := processes[worker.parent]
		if host == nil || host.pid <= 1 || host == worker {
			continue
		}
		exe, other := host.executable(), worker.executable()
		if exe.ino == 0 || exe.ino != other.ino || exe.dev != other.dev {
			continue
		}
		for _, f := range worker.files {
			if !filepath.IsAbs(f.name) || filepath.Base(f.name) != ".vere.lock" {
				continue
			}
			root := filepath.Dir(f.name)
			var lock syscall.Stat_t
			if syscall.Lstat(f.name, &lock) != nil || !f.matches(&lock) || lockPID(root) != worker.pid {
				continue
			}
			storage := false
			for _, file := range worker.files {
				if file.kind == "REG" && strings.HasPrefix(file.name, filepath.Join(root, ".urb")+string(filepath.Separator)) && (filepath.Base(file.name) == "data.mdb" || filepath.Base(file.name) == "image.bin") {
					storage = true
					break
				}
			}
			if !storage {
				continue
			}
			data, err := pierFile(filepath.Join(root, ".http.ports"))
			if err != nil {
				continue
			}
			port := webPort(data)
			if !host.listens(port, false) {
				continue
			}
			for _, line := range strings.Split(data, "\n") {
				fields := strings.Fields(line)
				if len(fields) != 3 || fields[1] != "insecure" || fields[2] != "loopback" {
					continue
				}
				lens, _ := strconv.Atoi(fields[0])
				if lens != port && host.listens(lens, true) {
					result = append(result, ship{Source: "Terminal", Folder: filepath.Base(root), root: root, pid: host.pid, worker: worker.pid, Port: port, lens: lens})
					break
				}
			}
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].root < result[j].root })
	return result
}

func (s ship) sameProcess(other ship) bool {
	return s.pid > 0 && s.pid == other.pid && s.worker == other.worker && s.root == other.root && s.Port == other.Port && s.lens == other.lens
}

func (s ship) verified(reg string) bool {
	if s.Port == 0 || s.Name == "" {
		return false
	}
	if s.worker != 0 {
		ps, _ := localProcesses(s.pid, s.worker)
		for _, v := range terminalCandidates(ps) {
			if s.sameProcess(v) {
				return true
			}
		}
	} else {
		list, _ := discover(reg)
		for _, v := range list {
			if s.Name == v.Name && s.sameProcess(v) {
				return true
			}
		}
	}
	return false
}

// Never use the folder name as a Terminal ship's identity. Cache the answer
// only while the same process pair still owns the pier and both listeners.
func terminalIdentity(ctx context.Context, s ship) string {
	query, closeClient := lensQuery(ctx, s.lens)
	defer closeClient()
	answer := query("our")
	if strings.HasPrefix(answer, "~") && shipID.MatchString(answer[1:]) {
		return answer[1:]
	}
	return ""
}

func mergeLocal(ships, previous, candidates []ship) []ship {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	candidates = append([]ship(nil), candidates...)
	var checks sync.WaitGroup
	for i, s := range candidates {
		known := false
		for _, v := range ships {
			if v.Port != 0 && (v.pid == s.pid || v.root == s.root) {
				known = true
				break
			}
		}
		if known {
			continue
		}
		for _, old := range previous {
			if s.sameProcess(old) {
				candidates[i].Name = old.Name
				break
			}
		}
		if candidates[i].Name == "" {
			checks.Go(func() { candidates[i].Name = terminalIdentity(ctx, s) })
		}
	}
	checks.Wait()
	conflicts := map[string]bool{}
	for _, s := range candidates {
		if s.Name == "" || conflicts[s.Name] {
			continue
		}
		s.Title = "~" + s.Name
		index := -1
		for i, v := range ships {
			if v.Name == s.Name {
				index = i
				break
			}
		}
		if index < 0 {
			ships = append(ships, s)
			continue
		}
		old := ships[index]
		if old.Port != 0 {
			conflicts[s.Name] = true
			ships[index] = ship{Name: s.Name, Title: s.Title, Issue: "Two running piers report this ship name. Stop the duplicate before enabling access."}
			continue
		}
		if old.root == s.root && old.Title != "" {
			s.Title = old.Title
		}
		ships[index] = s
	}
	return ships
}

func (a *app) choosePier(folder string) error {
	root, err := filepath.EvalSymlinks(folder)
	if errors.Is(err, os.ErrPermission) {
		return errors.New(permissionIssue)
	}
	if err != nil || !filepath.IsAbs(root) {
		return errors.New("Choose the running ship’s pier folder.")
	}
	worker := lockPID(root)
	if worker <= 1 {
		return errors.New("No active Vere lock found. Start the ship and select its pier folder.")
	}
	ps, _ := localProcesses(worker)
	if ps[worker] == nil || ps[worker].parent <= 1 {
		return errors.New("This pier has no running worker under your Mac account.")
	}
	if a.selectedPiers == nil {
		a.selectedPiers = map[string][2]int{}
	}
	a.selectedPiers[root] = [2]int{ps[worker].parent, worker}
	if err := a.refresh(); err != nil {
		delete(a.selectedPiers, root)
		return err
	}
	for _, s := range a.ships {
		if s.root == root && s.Port != 0 {
			return nil
		}
	}
	delete(a.selectedPiers, root)
	return errors.New("Couldn’t verify this pier. Wait for Landscape and the local loopback port, then try again.")
}
