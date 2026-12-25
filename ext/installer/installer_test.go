package installer

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/Shougo/goda-pm.vim/pm"
	"github.com/Shougo/goda.vim/sdk"
)

func TestTimeAgo(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		d    time.Duration
		want string
	}{
		{-time.Second, "just now"},
		{time.Second, "1 second ago"},
		{2 * time.Minute, "2 minutes ago"},
		{time.Hour, "1 hour ago"},
		{3 * 24 * time.Hour, "3 days ago"},
		{60 * 24 * time.Hour, "2 months ago"},
		{362 * 24 * time.Hour, "11 months ago"},
		{365 * 24 * time.Hour, "1 year ago"},
		{800 * 24 * time.Hour, "2 years ago"},
	}
	for _, tt := range tests {
		if got := TimeAgo(now.Add(-tt.d), now); got != tt.want {
			t.Errorf("%v: got %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestFormatPlugin(t *testing.T) {
	u := &updated{plugin: pm.Plugin{"name": "foo"}, url: "https://github.com/a/foo", oldRev: "1", newRev: "2", changesCount: 2}
	if got := formatPlugin(u, time.Now()); got != "  foo(2 changes)\n    https://github.com/a/foo/compare/1...2" {
		t.Errorf("got %q", got)
	}
}

func TestCheckInstalledFiles(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("a\n see https://example.com/x.zip now\n"), 0o644)
	m := checkInstalledFiles(DefaultParams(), pm.Plugin{"path": dir})
	if len(m) != 1 || m[0].line != 2 || m[0].column != 6 || m[0].url != "https://example.com/x.zip" {
		t.Errorf("got %+v", m)
	}
}

func TestLogSkipped(t *testing.T) {
	logFile := filepath.Join(t.TempDir(), "log.txt")
	r := &run{e: New(Params{}), logFile: logFile}
	frozen := pm.Plugin{"name": "frozen.vim", "extAttrs": map[string]any{"installerFrozen": true}}
	plain := pm.Plugin{"name": "plain.vim"}
	got := r.notFrozen([]pm.Plugin{plain, frozen})
	if len(got) != 1 || got[0].Name() != "plain.vim" {
		t.Errorf("notFrozen: %v", got)
	}
	r.logTargets(got)
	r.skipped(plain, "no new commits")
	b, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	want := "frozen.vim: skipped: frozen (installerFrozen)\n" +
		"Targets: plain.vim\n" +
		"plain.vim: skipped: no new commits\n"
	if string(b) != want {
		t.Errorf("log:\n%s\nwant:\n%s", b, want)
	}
}

// fakeHost answers the calls of the hooks and builds.
type fakeHost struct{ hookErrors []any }

func (fakeHost) Meta() sdk.Meta { return sdk.Meta{} }
func (h fakeHost) Call(_ context.Context, fn string, _ ...any) (any, error) {
	switch fn {
	case "goda_pm#util#_call_hook":
		return h.hookErrors, nil
	case "getcwd":
		return "/", nil
	case "isdirectory":
		return int64(0), nil
	}
	return nil, nil
}
func (fakeHost) Notify(context.Context, string, ...any) error { return nil }
func (fakeHost) Eval(context.Context, string) (any, error) {
	if runtime.GOOS == "windows" {
		return []any{"cmd.exe", "/c"}, nil
	}
	return []any{"/bin/sh", "-c"}, nil
}
func (fakeHost) Cmd(context.Context, string) error { return nil }

func TestLogFailures(t *testing.T) {
	logFile := filepath.Join(t.TempDir(), "log.txt")
	r := &run{e: New(Params{}), ctx: context.Background(), logFile: logFile,
		a: pm.ActionArgs{Host: fakeHost{hookErrors: []any{"boom (function x, line 1)"}}}}
	// A build that fails, in the shell of the platform ('shell').
	build := "echo broken >&2; exit 3"
	if runtime.GOOS == "windows" {
		build = "echo broken>&2& exit /b 3"
	}
	p := pm.Plugin{"name": "cfg.vim", "path": t.TempDir(), "hook_post_update": "throw 'boom'",
		"extAttrs": map[string]any{"installerBuild": build}}
	r.callHook("post_update", p)
	if r.build(p) {
		t.Error("build: no failure")
	}
	b, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	want := "cfg.vim: hook_post_update failed: boom (function x, line 1)\n" +
		"broken\n" +
		"cfg.vim: installerBuild failed with exit code 3: " + build + "\n"
	if string(b) != want {
		t.Errorf("log:\n%s\nwant:\n%s", b, want)
	}
}

// rebuildHost has goda_pm#_rebuild() or not, and records the calls.
type rebuildHost struct {
	fakeHost
	exists bool
	calls  *[]string
}

func (h rebuildHost) Eval(_ context.Context, expr string) (any, error) {
	if expr == "exists('*goda_pm#_rebuild')" {
		if h.exists {
			return int64(1), nil
		}
		return int64(0), nil
	}
	return h.fakeHost.Eval(context.Background(), expr)
}

func (h rebuildHost) Call(ctx context.Context, fn string, args ...any) (any, error) {
	*h.calls = append(*h.calls, fn)
	return h.fakeHost.Call(ctx, fn, args...)
}

func TestRebuild(t *testing.T) {
	for _, exists := range []bool{true, false} {
		var calls []string
		r := &run{e: New(Params{}), ctx: context.Background(),
			a: pm.ActionArgs{Host: rebuildHost{exists: exists, calls: &calls}}}
		r.rebuild()
		if got := slices.Contains(calls, "goda_pm#_rebuild"); got != exists {
			t.Errorf("goda_pm#_rebuild() exists %v: called %v (%v)", exists, got, calls)
		}
	}
}

func TestNewParams(t *testing.T) {
	r, err := New(Params{MaxProcesses: 2, CheckExts: []string{"exe"}}).newRun(context.Background(),
		pm.ActionArgs{ExtParams: pm.Params{"wait": 10}})
	if err != nil {
		t.Fatal(err)
	}
	// The zero fields are the defaults.
	if p := r.params; p.MaxProcesses != 2 || p.Wait != 10 || p.MaxInactiveDays != 180 || !slices.Equal(p.CheckExts, []string{"exe"}) {
		t.Errorf("params %+v", p)
	}
}
