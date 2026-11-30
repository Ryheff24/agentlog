package logdir

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func touch(t *testing.T, path string) {
	t.Helper()
	mkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, target, name string) {
	t.Helper()
	mkdir(t, filepath.Dir(name))
	if err := os.Symlink(target, name); err != nil {
		t.Fatal(err)
	}
}

// What each kind of entry in a log folder counts as.
func TestIsDirFollowsLinks(t *testing.T) {
	root := t.TempDir()
	elsewhere := t.TempDir()
	mkdir(t, filepath.Join(root, "dir"))
	touch(t, filepath.Join(root, "file.jsonl"))
	mkdir(t, filepath.Join(elsewhere, "C--Users-me-proj"))
	touch(t, filepath.Join(elsewhere, "log.jsonl"))
	// Under WSL a project folder links into the Windows profile.
	link(t, filepath.Join(elsewhere, "C--Users-me-proj"), filepath.Join(root, "-home-me-proj"))
	link(t, filepath.Join(elsewhere, "log.jsonl"), filepath.Join(root, "linked.jsonl"))
	// A link into a drive that isn't mounted leads nowhere.
	link(t, filepath.Join(elsewhere, "gone"), filepath.Join(root, "dangling"))

	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, e := range entries {
		got[e.Name()] = IsDir(root, e)
	}
	want := map[string]bool{"dir": true, "file.jsonl": false, "-home-me-proj": true, "linked.jsonl": false, "dangling": false}
	for name, w := range want {
		if got[name] != w {
			t.Errorf("IsDir(%s) = %v, want %v", name, got[name], w)
		}
	}
}

// A folder reached by its own name and through a link is one folder.
func TestSeenKnowsAFolderByWhereItIs(t *testing.T) {
	root := t.TempDir()
	mkdir(t, filepath.Join(root, "real"))
	link(t, filepath.Join(root, "real"), filepath.Join(root, "alias"))
	s := Seen{}
	if !s.First(filepath.Join(root, "alias")) {
		t.Fatal("first sight of a folder through a link was taken as seen")
	}
	if s.First(filepath.Join(root, "real")) {
		t.Error("the folder the link leads to was taken as new")
	}
	if s.First(filepath.Join(root, "missing")) {
		t.Error("a folder that isn't there was taken as new")
	}
}

// The walk finds every log however the folders are linked, spelt through the
// links, and ends where a link turns back up the tree.
func TestWalkFollowsLinkedFolders(t *testing.T) {
	home := t.TempDir()
	windows := t.TempDir()
	// The sessions folder itself is a link, and so is one year inside the
	// tree it leads to.
	touch(t, filepath.Join(windows, "sessions", "2026", "11", "29", "rollout-b.jsonl"))
	touch(t, filepath.Join(windows, "older", "11", "01", "rollout-a.jsonl"))
	link(t, filepath.Join(windows, "older"), filepath.Join(windows, "sessions", "2025"))
	link(t, filepath.Join(windows, "sessions"), filepath.Join(home, "sessions"))
	// A link back up the tree, and a second link to a folder already read.
	link(t, filepath.Join(windows, "sessions"), filepath.Join(windows, "sessions", "2026", "loop"))
	link(t, filepath.Join(windows, "older", "11"), filepath.Join(windows, "sessions", "again"))
	// A linked log, and a link into a drive that isn't there.
	touch(t, filepath.Join(windows, "loose.jsonl"))
	link(t, filepath.Join(windows, "loose.jsonl"), filepath.Join(windows, "sessions", "2026", "linked.jsonl"))
	link(t, filepath.Join(windows, "gone"), filepath.Join(windows, "sessions", "2026", "dangling"))

	var got []string
	Walk([]string{filepath.Join(home, "sessions"), filepath.Join(home, "missing")}, func(path string) {
		rel, err := filepath.Rel(home, path)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, filepath.ToSlash(rel))
	})
	want := []string{
		"sessions/2025/11/01/rollout-a.jsonl",
		"sessions/2026/11/29/rollout-b.jsonl",
		"sessions/2026/dangling",
		"sessions/2026/linked.jsonl",
	}
	if !slices.Equal(got, want) {
		t.Errorf("walk =\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// Two roots that are one folder (an archive linked to the live folder) are
// read once.
func TestWalkReadsAFolderOnceAcrossRoots(t *testing.T) {
	home := t.TempDir()
	touch(t, filepath.Join(home, "sessions", "rollout-a.jsonl"))
	link(t, filepath.Join(home, "sessions"), filepath.Join(home, "archived_sessions"))
	var got []string
	Walk([]string{filepath.Join(home, "sessions"), filepath.Join(home, "archived_sessions")}, func(path string) {
		got = append(got, path)
	})
	if len(got) != 1 {
		t.Errorf("walk = %v, want the one log once", got)
	}
}

// A folder that can't be listed is passed over, and the rest is still read.
func TestWalkSkipsAnUnreadableFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every folder")
	}
	root := t.TempDir()
	touch(t, filepath.Join(root, "a", "rollout-a.jsonl"))
	touch(t, filepath.Join(root, "b", "rollout-b.jsonl"))
	if err := os.Chmod(filepath.Join(root, "a"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "a"), 0o755) })
	var got []string
	Walk([]string{root}, func(path string) { got = append(got, filepath.Base(path)) })
	if !slices.Equal(got, []string{"rollout-b.jsonl"}) {
		t.Errorf("walk = %v", got)
	}
}
