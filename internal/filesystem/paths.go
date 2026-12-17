package filesystem

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
)

// Realpath returns the canonical path of path, as printed by realpath.
//
// Ported from src/utils/filesystem.js realpath.
func (f *Filesystem) Realpath(ctx context.Context, path string) (string, error) {
	res, err := f.run(ctx, "realpath", []string{path}, "")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

// PathExists reports whether path exists. A missing path is (false, nil).
//
// Ported from src/utils/filesystem.js pathExists (the Windows UNKNOWN retry is dropped).
func PathExists(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return false, err
}

// IsSymbolicLink reports whether path is a symbolic link; it does not follow it.
//
// Ported from src/utils/filesystem.js isSymbolicLink.
func IsSymbolicLink(path string) (bool, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	return fi.Mode()&fs.ModeSymlink != 0, nil
}

// Symlink runs ln -s opts... target link.
//
// Ported from src/utils/filesystem.js symlink.
func (f *Filesystem) Symlink(ctx context.Context, target, link string, opts []string) error {
	_, err := f.run(ctx, "ln", append(append([]string{"-s"}, opts...), target, link), "")
	return err
}

// Rm runs rm with opts.
//
// Ported from src/utils/filesystem.js rm.
func (f *Filesystem) Rm(ctx context.Context, opts []string) error {
	_, err := f.run(ctx, "rm", slices.Clone(opts), "")
	return err
}

// Touch runs touch opts... path.
//
// Ported from src/utils/filesystem.js touch.
func (f *Filesystem) Touch(ctx context.Context, path string, opts []string) error {
	_, err := f.run(ctx, "touch", append(slices.Clone(opts), path), "")
	return err
}

// Dirname returns the output of dirname path, trimmed.
//
// Ported from src/utils/filesystem.js dirname.
func (f *Filesystem) Dirname(ctx context.Context, path string) (string, error) {
	res, err := f.run(ctx, "dirname", []string{path}, "")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

// Mkdir runs mkdir opts... path.
//
// Ported from src/utils/filesystem.js mkdir.
func (f *Filesystem) Mkdir(ctx context.Context, path string, opts []string) error {
	_, err := f.run(ctx, "mkdir", append(slices.Clone(opts), path), "")
	return err
}

// Rmdir runs rmdir opts... path.
//
// Ported from src/utils/filesystem.js rmdir.
func (f *Filesystem) Rmdir(ctx context.Context, path string, opts []string) error {
	_, err := f.run(ctx, "rmdir", append(slices.Clone(opts), path), "")
	return err
}
