package updater

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

var errTimeout = errors.New("timeout waiting for process exit")

// RunApply is the apply-update helper mode: it waits for pid (the old
// daemon) to exit, swaps staged binaries into target, then relaunches
// the daemon with args. It runs as the staged rdd-daemon binary so the
// target binary is free to be overwritten.
func RunApply(target string, pid int, staging string, args []string) error {
	if err := waitExit(pid, 60*time.Second); err != nil {
		return fmt.Errorf("old daemon did not exit: %w", err)
	}
	entries, err := os.ReadDir(staging)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		src := filepath.Join(staging, e.Name())
		dst := filepath.Join(target, e.Name())
		old := dst + ".old"
		os.Remove(old)
		if _, err := os.Stat(dst); err == nil {
			if err := os.Rename(dst, old); err != nil {
				return fmt.Errorf("backup %s: %w", dst, err)
			}
		}
		if err := copyFile(src, dst); err != nil {
			// rollback attempt
			os.Rename(old, dst)
			return fmt.Errorf("install %s: %w", dst, err)
		}
		os.Remove(old)
	}

	// Relaunch the daemon with the caller's args.
	daemon := filepath.Join(target, exeName("rdd-daemon"))
	cmd := exec.Command(daemon, args...)
	cmd.Dir = target
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("relaunch daemon: %w", err)
	}
	log.Printf("updater: swapped binaries in %s, daemon relaunched", target)
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// CleanStaging removes a leftover staging dir — called at daemon start
// (the helper can't delete its own running exe directory).
func CleanStaging(dir string) {
	if dir == "" {
		return
	}
	os.RemoveAll(filepath.Join(dir, "update-staging"))
}

// untar extracts a plain tar archive's regular files into dst.
func untar(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	return untarFrom(tar.NewReader(f), dst)
}

// untargz extracts a .tar.gz archive's regular files into dst.
func untargz(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	return untarFrom(tar.NewReader(gz), dst)
}

func untarFrom(tr *tar.Reader, dst string) error {
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		p := filepath.Join(dst, filepath.Base(hdr.Name))
		w, err := os.OpenFile(p, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(hdr.Mode)|0o755)
		if err != nil {
			return err
		}
		if _, err := io.Copy(w, tr); err != nil {
			w.Close()
			return err
		}
		w.Close()
	}
}
