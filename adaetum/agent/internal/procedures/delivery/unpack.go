package delivery

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Adaetum/Adaetum/agent/internal/runs"
)

const scripts = "ansible/ansible-scripts/"

// needed must be in a bundle this agent can use. finish-first-boot.sh is also how a bundle
// says it can run one step at a time: an older one would ignore that request and run the
// whole of first boot for every step.
var needed = []string{scripts + "bundle-bootstrap", scripts + "bootstrap/prepare-runner-host.sh", scripts + "bootstrap/finish-first-boot.sh"}

// install downloads body, checks it against want, and makes dir hold exactly its content.
// Until everything has been checked and unpacked beside dir, dir is not touched.
//
// The entries of dir are replaced one by one and dir itself is kept, because the runner pod
// mounts that directory: renaming a new directory into its place would leave a running pod
// looking at the deleted one. The marker is removed first and written last, so an
// interrupted replacement is seen as "not installed" and done again.
func install(body io.Reader, dir, want string) (err error) {
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	// Left behind only if the machine lost power halfway.
	if stale, _ := filepath.Glob(filepath.Join(parent, ".bundle-*")); len(stale) > 0 {
		for _, path := range stale {
			os.RemoveAll(path)
		}
	}
	work, err := os.MkdirTemp(parent, ".bundle-*") // same file system, so rename works
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	archive := filepath.Join(work, "bundle.tar.gz")
	if err := download(body, archive, want); err != nil {
		return err
	}
	fresh, old := filepath.Join(work, "new"), filepath.Join(work, "old")
	if err := unpack(archive, fresh); err != nil {
		return runs.BrokenBecause(runs.CodeConfig, "the bundle cannot be unpacked: "+err.Error())
	}
	for _, name := range needed {
		if info, err := os.Stat(filepath.Join(fresh, name)); err != nil || !info.Mode().IsRegular() {
			return runs.BrokenBecause(runs.CodeConfig, "the bundle has no "+name+", so it is older than this agent; publish it again from the current checkout")
		}
	}

	marker := filepath.Join(dir, ".bundle-sha256")
	if err := os.Remove(marker); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := errors.Join(os.MkdirAll(dir, 0o755), os.Mkdir(old, 0o700)); err != nil {
		return err
	}
	if err := moveAll(dir, old); err != nil {
		return err
	}
	if err := moveAll(fresh, dir); err != nil {
		return err
	}
	return os.WriteFile(marker, []byte(want+"\n"), 0o644)
}

func moveAll(from, to string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := os.Rename(filepath.Join(from, entry.Name()), filepath.Join(to, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func download(body io.Reader, path, want string) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	sum := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, sum), io.LimitReader(body, maxBundle+1))
	var onDisk *os.PathError
	switch {
	case errors.As(err, &onDisk):
		return runs.BrokenBecause(runs.CodeDisk, "the bundle cannot be saved: "+onDisk.Err.Error())
	case err != nil:
		return runs.Transient(runs.CodeNetwork, fmt.Errorf("downloading the bundle: %w", withoutAddress(err)))
	case size > maxBundle:
		return runs.BrokenBecause(runs.CodeConfig, "the published bundle is too large to be one")
	}
	if got := hex.EncodeToString(sum.Sum(nil)); got != want {
		// Usually a publish in progress: the bundle and the payload naming it are two
		// uploads. If waiting is not enough the run fails, and the agent continues it once
		// the new payload is there (Changed).
		return runs.Transient(runs.CodeConfig, fmt.Errorf("the bundle's checksum is %.12s and the runtime payload says %.12s", got, want))
	}
	return file.Close()
}

// unpack extracts the archive into dir, which must not exist. Only plain files and
// directories inside dir are accepted. The bundle has no links, and refusing them leaves no
// way for one entry to redirect where a later one is written.
func unpack(archive, dir string) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	zipped, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	for entries := tar.NewReader(zipped); ; {
		header, err := entries.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if header.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		if !filepath.IsLocal(header.Name) {
			return fmt.Errorf("%q is outside the bundle", header.Name)
		}
		name := filepath.Clean(header.Name)
		target := filepath.Join(dir, name)
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := writeEntry(target, name, header, entries); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%q is not a plain file or directory", header.Name)
		}
	}
}

func writeEntry(target, name string, header *tar.Header, content io.Reader) error {
	mode := os.FileMode(0o644)
	if header.Mode&0o111 != 0 {
		mode = 0o755
	}
	// A bundle built on Windows has no execute bits, and its scripts must still run here.
	if strings.HasPrefix(name, scripts) && (strings.HasSuffix(name, ".sh") || filepath.Ext(name) == "") {
		mode = 0o755
	}
	file, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, content)
	return errors.Join(err, file.Chmod(mode), file.Close())
}
