package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type showOptions struct {
	split string
	ratio int
}

// The panel's block ID is remembered per agent pane, so show is idempotent,
// hide can close it, and two agents in one project each get their own panel
// on the same list.
func viewerPath(name string) string {
	return filepath.Join(listDir(name), "viewers", slug(os.Getenv("REX_BLOCK")))
}

func viewerOpen(name string) (string, bool) {
	data, err := os.ReadFile(viewerPath(name))
	id := strings.TrimSpace(string(data))
	if err != nil || id == "" {
		return "", false
	}
	return id, exec.Command("rex", "block", "inspect", id).Run() == nil
}

func showPane(name string, opt showOptions) error {
	if id, ok := viewerOpen(name); ok {
		fmt.Println(id)
		return nil
	}
	if _, err := exec.LookPath("rex"); err != nil || os.Getenv("REX_SERVER") == "" {
		return errors.New("not inside Rex; run `hoopoe view` to use the panel in this terminal")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	anchor := os.Getenv("REX_BLOCK")
	args := []string{"split", "--focus=false", "--split", opt.split, "--ratio", strconv.Itoa(opt.ratio),
		"--shell=none", "--label", "Hoopoe"}
	if anchor != "" {
		args = append(args, "-b", anchor)
	}
	// Rex starts the panel in its own environment, so the lists folder goes
	// on the command line.
	args = append(args, "--", "/usr/bin/env", "HOOPOE_HOME="+home(), self, "--list", name, "view")
	cmd := exec.Command("rex", args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("rex split: %w", err)
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return errors.New("rex split printed no block ID")
	}
	id := fields[len(fields)-1]
	if anchor != "" {
		// Re-place the pane so the ratio holds whatever the split gave it.
		_ = exec.Command("rex", "block", "move", id, opt.split, anchor, "--ratio", strconv.Itoa(opt.ratio)).Run()
	}
	if err := os.MkdirAll(filepath.Dir(viewerPath(name)), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(viewerPath(name), []byte(id+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Println(id)
	return nil
}

func hidePane(name string) error {
	id, ok := viewerOpen(name)
	os.Remove(viewerPath(name))
	if !ok {
		return nil
	}
	return exec.Command("rex", "block", "close", id).Run()
}
