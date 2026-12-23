// Package bootstate is what the first-boot chunks share: the settings the installation
// media and the runtime payload left on this machine, and the few facts one chunk
// leaves for a later one.
//
// It exists so that every chunk stays runnable alone. A chunk never receives a value
// from another chunk in memory; it reads the machine, so a restart, a retry or a newer agent
// starts from the same facts.
package bootstate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"strings"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/envfile"
	"github.com/Adaetum/Adaetum/agent/internal/runs"
)

const (
	// Dir holds first boot's own records. Nothing in it is secret.
	Dir = "/var/lib/adaetum/first-boot"
	// DoneFile says first boot has finished. The bundle's finish step writes it. Its name is
	// the one machines installed earlier already have, so an agent put on one of those knows.
	DoneFile = "/var/lib/tailscale-firstboot.done"
	// SettingsFile and BundleSettingsFile are written by the kickstart; PayloadFile is
	// fetched. The finish step deletes all three.
	SettingsFile       = "/etc/tailscale-firstboot.env"
	BundleSettingsFile = "/etc/ansible-bundle-bootstrap.env"
	PayloadFile        = "/etc/bootstrap-runtime.env"
	// BundleDir is where the recovery bundle lives. The runner pod mounts it.
	BundleDir = "/opt/ansible-runner"
	// BundleMarker records which bundle is installed there.
	BundleMarker = BundleDir + "/.bundle-sha256"

	modeFile    = Dir + "/mode"
	closingFile = Dir + "/closing"
)

// Lock is held by every step that changes what first boot is building, so the whole
// procedure and one of its chunks started by hand can never work at the same time.
const Lock = "first-boot"

// Files is the machine's file system, as far as first boot needs it.
type Files interface {
	Read(path string) ([]byte, error)
	Stat(path string) (fs.FileInfo, error)
	MkdirAll(path string, mode fs.FileMode) error
	WriteAtomic(path string, data []byte, mode fs.FileMode) error
	Remove(path string) error
}

var placeholder = regexp.MustCompile(`^__[A-Za-z0-9_]+__$`)

// Settings merges the settings files. A later file wins, but a blank never erases a
// value: the kickstart's files carry blank entries for everything the payload brings.
// A name the renderer left unfilled (__LIKE_THIS__) counts as blank.
func Settings(files Files) (map[string]string, error) {
	out := map[string]string{}
	for _, path := range []string{SettingsFile, BundleSettingsFile, PayloadFile} {
		values, err := ReadEnv(files, path)
		if err != nil {
			return nil, err
		}
		maps.Copy(out, values)
	}
	return out, nil
}

// ReadEnv reads one settings file without its blank entries. A missing file is empty.
func ReadEnv(files Files, path string) (map[string]string, error) {
	data, err := files.Read(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	values, err := envfile.Parse(data)
	if err != nil {
		return nil, runs.BrokenBecause(runs.CodeConfig, fmt.Sprintf("%s cannot be used: %v", path, err))
	}
	maps.DeleteFunc(values, func(_, value string) bool { return value == "" || placeholder.MatchString(value) })
	return values, nil
}

// True reads a switch the way the scripts do.
func True(value string) bool {
	switch strings.ToLower(value) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func exists(files Files, path string) bool {
	_, err := files.Stat(path)
	return err == nil
}

// Finished says whether first boot has finished on this machine.
func Finished(files Files) bool { return exists(files, DoneFile) }

// FinishedAt is when first boot finished, or no time if it has not.
func FinishedAt(files Files) time.Time {
	info, err := files.Stat(DoneFile)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// Mode is whether this machine creates the cluster or joins one that exists.
type Mode string

const (
	Start Mode = "start"
	Join  Mode = "join"
)

// ReadMode returns the recorded mode, or "" when it has not been decided.
func ReadMode(files Files) Mode {
	data, _ := files.Read(modeFile)
	switch mode := Mode(strings.TrimSpace(string(data))); mode {
	case Start, Join:
		return mode
	}
	return ""
}

// WriteMode records the mode.
func WriteMode(files Files, mode Mode) error { return write(files, modeFile, string(mode)) }

// Closing says whether first boot has begun destroying what it was given. From then on the
// temporary secrets are missing on purpose and must not be made again.
func Closing(files Files) bool { return exists(files, closingFile) }

// BeginClosing records that. It is called BEFORE the first destructive command.
func BeginClosing(files Files) error { return write(files, closingFile, "") }

// SettingsRemoved says whether the settings are gone because first boot removed them, as
// opposed to never having been there.
func SettingsRemoved(files Files) bool {
	return Closing(files) && !exists(files, SettingsFile)
}

func write(files Files, path, text string) error {
	if err := files.MkdirAll(Dir, 0o700); err != nil {
		return fmt.Errorf("creating %s: %w", Dir, err)
	}
	return files.WriteAtomic(path, []byte(text+"\n"), 0o600)
}

// SkipWhen returns the procedure with every step already satisfied while skip says so.
// First boot uses it to keep a finished machine finished: a chunk that would find its
// inputs missing, because they were deleted on purpose, has nothing left to do.
func SkipWhen(p *runs.Procedure, skip func() bool) *runs.Procedure {
	out := *p
	out.Steps = append([]runs.Step(nil), p.Steps...)
	for i := range out.Steps {
		out.Steps[i].Check = skipping(skip, out.Steps[i].Check)
	}
	return &out
}

type check = func(context.Context, runs.Env) (runs.Status, error)

func skipping(skip func() bool, check check) check {
	return func(ctx context.Context, env runs.Env) (runs.Status, error) {
		if skip() {
			return runs.Satisfied, nil
		}
		return check(ctx, env)
	}
}
