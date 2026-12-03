package clauderuntime

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

type wslFixtureRun struct {
	dir    string
	leader int
}

func wslFixtureRuns(t *testing.T, home, id string) []wslFixtureRun {
	t.Helper()
	dir := filepath.Join(home, wslConfigBase, id, "runs")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var runs []wslFixtureRun
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		run := filepath.Join(dir, entry.Name())
		data, err := os.ReadFile(filepath.Join(run, "leader"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Error(err)
			continue
		}
		leader, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil || leader < 2 {
			t.Errorf("invalid fixture group leader %q in %s", data, run)
			continue
		}
		runs = append(runs, wslFixtureRun{dir: run, leader: leader})
	}
	return runs
}

func (run wslFixtureRun) stop(t *testing.T) {
	t.Helper()
	// Check the exact fixture arguments before signalling a recorded group ID.
	cmdline, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(run.leader), "cmdline"))
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		t.Error(err)
		return
	}
	args := strings.Split(string(cmdline), "\x00")
	for i, arg := range args[:len(args)-1] {
		if arg == "snow-owned" && args[i+1] == run.dir {
			run.stopGroup(t)
			return
		}
	}

}

func (run wslFixtureRun) stopGroup(t *testing.T) {
	t.Helper()
	group, err := syscall.Getpgid(run.leader)
	if errors.Is(err, syscall.ESRCH) {
		return
	}
	if err != nil {
		t.Error(err)
		return
	}
	if group != run.leader {
		t.Errorf("fixture leader %d belongs to process group %d", run.leader, group)
		return
	}
	if err := syscall.Kill(-group, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		t.Errorf("stop fixture process group: %v", err)
	}
}

func (run wslFixtureRun) hasLiveProcess() (bool, error) {
	statuses, err := exec.Command("ps", "-eo", "pgid=,stat=").Output()
	if err != nil {
		return false, fmt.Errorf("list fixture process group: %w", err)
	}
	group := strconv.Itoa(run.leader)
	for _, line := range strings.Split(string(statuses), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == group && !strings.HasPrefix(fields[1], "Z") {
			return true, nil
		}
	}
	return false, nil
}

func (run wslFixtureRun) waitStopped(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for {
		live, err := run.hasLiveProcess()
		if err != nil {
			t.Fatal(err)
		}
		if !live {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("fixture process group %d still runs after cleanup", run.leader)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
