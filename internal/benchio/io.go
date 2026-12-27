package benchio

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type Environment struct {
	Go            string            `json:"go_version"`
	OS            string            `json:"os"`
	Arch          string            `json:"architecture"`
	CPUs          int               `json:"logical_cpus"`
	GOMAXPROCS    int               `json:"gomaxprocs"`
	GitRevision   string            `json:"git_revision"`
	Dirty         *bool             `json:"git_worktree_dirty"`
	Machine       string            `json:"machine_label"`
	ExternalTools map[string]string `json:"external_tools,omitempty"`
}

func Capture(ctx context.Context, machine string) Environment {
	e := Environment{Go: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH, CPUs: runtime.NumCPU(), GOMAXPROCS: runtime.GOMAXPROCS(0), Machine: machine}
	if output, err := exec.CommandContext(ctx, "git", "rev-parse", "HEAD").Output(); err == nil {
		e.GitRevision = strings.TrimSpace(string(output))
	}
	if output, err := exec.CommandContext(ctx, "git", "status", "--porcelain").Output(); err == nil {
		dirty := len(output) > 0
		e.Dirty = &dirty
	}
	return e
}

func ReadJSON(path string, dest any) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return fmt.Errorf("%s: trailing data", path)
	}
	return nil
}

// WriteJSON publishes a complete result atomically. Encoding and write errors
// are returned; a partial JSON document is never presented as a completed report.
func WriteJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".result-*.json")
	if err != nil {
		return err
	}
	temporary := file.Name()
	defer os.Remove(temporary)
	if _, err := file.Write(append(data, '\n')); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

func RunDirectory(parent, prefix string) (string, error) {
	if parent == "" {
		return "", fmt.Errorf("output directory is required")
	}
	if err := os.MkdirAll(parent, 0755); err != nil {
		return "", err
	}
	return os.MkdirTemp(parent, prefix+"-"+time.Now().UTC().Format("20060102T150405Z")+"-")
}
