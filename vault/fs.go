// Package vault is Memo's model of a folder of Markdown notes: safe file
// access inside the vault, parsing of links, tags and headings, an index
// of them, and renames that keep links pointing at their notes.
package vault

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// ErrOutside is returned for a path that leaves the vault or enters a
// dot folder such as .obsidian (MEMO-002, MEMO-003).
var ErrOutside = errors.New("path is outside the vault")

// Vault is an open folder. Paths it takes and returns are relative to its
// root, separated by slashes.
type Vault struct {
	Root string // absolute, symlinks resolved
}

func Open(root string) (*Vault, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(real)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, errors.New(root + " is not a folder")
	}
	return &Vault{Root: real}, nil
}

// Clean normalizes a vault-relative path and rejects one that escapes the
// root or names a hidden entry.
func Clean(rel string) (string, error) {
	rel = strings.ReplaceAll(rel, `\`, "/")
	if rel == "" || strings.HasPrefix(rel, "/") || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" || hasDrive(rel) {
		return "", ErrOutside
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == ".." || strings.HasPrefix(seg, ".") && seg != "." {
			return "", ErrOutside
		}
	}
	c := path.Clean(rel)
	if c == "." {
		return "", ErrOutside
	}
	return c, nil
}

// hasDrive catches "C:/..." on every OS: VolumeName only sees it on
// Windows, and a vault synced to Windows would read it as a drive path.
func hasDrive(rel string) bool {
	return len(rel) >= 2 && rel[1] == ':' && ('a' <= rel[0]|0x20 && rel[0]|0x20 <= 'z')
}

// Abs returns the absolute path of rel for writing. Every write, rename
// and delete Memo makes goes through it: besides Clean's checks, the
// nearest existing ancestor must resolve, through symlinks, inside the
// root.
func (v *Vault) Abs(rel string) (string, error) {
	c, err := Clean(rel)
	if err != nil {
		return "", err
	}
	p := filepath.Join(v.Root, filepath.FromSlash(c))
	probe := p
	for {
		real, err := filepath.EvalSymlinks(probe)
		if err == nil {
			if !within(v.Root, real) {
				return "", ErrOutside
			}
			return p, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return "", ErrOutside
		}
		probe = parent
	}
}

func within(root, p string) bool {
	r, err := filepath.Rel(root, p)
	return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) && !filepath.IsAbs(r)
}

// Rel converts an absolute path under the root to a vault path.
func (v *Vault) Rel(abs string) (string, bool) {
	r, err := filepath.Rel(v.Root, abs)
	if err != nil || r == "." || !within(v.Root, abs) {
		return "", false
	}
	return filepath.ToSlash(r), true
}

// Read returns a file's bytes.
func (v *Vault) Read(rel string) ([]byte, error) {
	p, err := v.Abs(rel)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}

// ReadScanned reads a file Scan listed. Scan walks only inside the root
// and skips symlinks, so the path needs no symlink resolution, which is
// slow on Windows.
func (v *Vault) ReadScanned(e Entry) ([]byte, error) {
	if _, err := Clean(e.Path); err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(v.Root, filepath.FromSlash(e.Path)))
}

// Hash identifies file content, for noticing changes on disk (MEMO-005).
type Hash [32]byte

func HashOf(b []byte) Hash { return sha256.Sum256(b) }

// Write replaces rel with data atomically: a temporary file in the same
// folder, synced, then renamed over it (MEMO-004). Missing folders are
// created.
func (v *Vault) Write(rel string, data []byte) error {
	p, err := v.Abs(rel)
	if err != nil {
		return err
	}
	return writeAtomic(p, data)
}

// writeHook lets tests fail a write half-way.
var writeHook func(f *os.File, data []byte) (int, error)

func writeAtomic(p string, data []byte) error {
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if st, err := os.Stat(p); err == nil {
		mode = st.Mode().Perm()
	}
	f, err := os.CreateTemp(dir, ".memo-save-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			f.Close()
			os.Remove(tmp)
		}
	}()
	write := f.Write
	if writeHook != nil {
		write = func(b []byte) (int, error) { return writeHook(f, b) }
	}
	if _, err := write(data); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	_ = os.Chmod(tmp, mode)
	if err := os.Rename(tmp, p); err != nil {
		return err
	}
	ok = true
	return nil
}

// Create makes a new file and fails if one exists.
func (v *Vault) Create(rel string, data []byte) error {
	p, err := v.Abs(rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Mkdir creates a folder.
func (v *Vault) Mkdir(rel string) error {
	p, err := v.Abs(rel)
	if err != nil {
		return err
	}
	return os.MkdirAll(p, 0o755)
}

// Move renames a file or folder within the vault; it refuses to replace
// an existing entry.
func (v *Vault) Move(from, to string) error {
	src, err := v.Abs(from)
	if err != nil {
		return err
	}
	dst, err := v.Abs(to)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(dst); err == nil && !strings.EqualFold(src, dst) {
		return fs.ErrExist
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.Rename(src, dst)
}

// Entry is a file or folder of the vault.
type Entry struct {
	Path  string // vault path
	Dir   bool
	Size  int64
	MTime int64 // unix nanoseconds
}

// IsNote reports whether a vault path is a Markdown note.
func IsNote(p string) bool { return strings.EqualFold(path.Ext(p), ".md") }

// IsImage reports whether a vault path is an image the preview can show.
func IsImage(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg":
		return true
	}
	return false
}

// Scan lists the vault's folders, notes and images, skipping hidden
// entries (and so .obsidian, .git and .trash) and symlinks.
func (v *Vault) Scan() ([]Entry, error) {
	var out []Entry
	err := filepath.WalkDir(v.Root, func(p string, d fs.DirEntry, err error) error {
		if p == v.Root {
			return err
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if err != nil {
			return nil // unreadable entry: leave it out, keep scanning
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		rel, _ := v.Rel(p)
		if d.IsDir() {
			out = append(out, Entry{Path: rel, Dir: true})
			return nil
		}
		if !IsNote(rel) && !IsImage(rel) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		out = append(out, Entry{Path: rel, Size: info.Size(), MTime: info.ModTime().UnixNano()})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, err
}

var bom = []byte{0xEF, 0xBB, 0xBF}

// SplitBOM separates a UTF-8 byte order mark from text, so the editor
// never shows it and a save puts it back (MEMO-011).
func SplitBOM(b []byte) (text string, hasBOM bool) {
	if bytes.HasPrefix(b, bom) {
		return string(b[3:]), true
	}
	return string(b), false
}

// JoinBOM is SplitBOM's inverse.
func JoinBOM(text []byte, hasBOM bool) []byte {
	if !hasBOM {
		return text
	}
	return append(append([]byte{}, bom...), text...)
}
