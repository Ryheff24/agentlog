// Package logdir lists the harnesses' log folders, following symbolic links.
//
// A log folder is often a link. Under WSL, a project's folder in
// ~/.claude/projects can link into the Windows profile, so Claude Code in
// Windows and in WSL write one history; a ~/.codex/sessions can do the same.
// A directory entry reports the link, not what it points to, so a listing
// that asks the entry alone sees a file and skips the whole folder.
package logdir

import (
	"io/fs"
	"os"
	"path/filepath"
)

// IsDir reports whether the entry e, listed in dir, is a directory or a link
// to one. A link that leads nowhere is not.
func IsDir(dir string, e fs.DirEntry) bool {
	if e.IsDir() {
		return true
	}
	if e.Type()&fs.ModeSymlink == 0 {
		return false
	}
	st, err := os.Stat(filepath.Join(dir, e.Name()))
	return err == nil && st.IsDir()
}

// Seen remembers directories by where they really are, so one reached through
// a link and again by its own name, or through two links, is read once.
type Seen map[string]bool

// First reports whether dir has not been seen before, and remembers it. A
// directory whose real path can't be found is reported as seen, since it
// can't be read either.
func (s Seen) First(dir string) bool {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil || s[real] {
		return false
	}
	s[real] = true
	return true
}

// Walk calls fn with the path of every file under the roots, in lexical
// order, following links to directories. The paths are spelt through the
// links, as the harness wrote them. Each directory is read once, so a link
// back up the tree ends there instead of looping. Roots and directories that
// can't be read are skipped.
func Walk(roots []string, fn func(path string)) {
	seen := Seen{}
	var walk func(dir string)
	walk = func(dir string) {
		if !seen.First(dir) {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			path := filepath.Join(dir, e.Name())
			if IsDir(dir, e) {
				walk(path)
			} else {
				fn(path)
			}
		}
	}
	for _, root := range roots {
		walk(root)
	}
}
