package installer_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Shougo/goda-pm-ext/ext/installer"
	"github.com/Shougo/goda-pm-ext/ext/protocol/git"
	httpproto "github.com/Shougo/goda-pm-ext/ext/protocol/http"
	"github.com/Shougo/goda-pm.vim/pm"
	"github.com/Shougo/goda.vim/sdk"
)

// syncHost is the editor with plugins; it records what is said and called.
type syncHost struct {
	base    string
	plugins []any
	done    chan string

	mu   sync.Mutex
	said []string
}

func (*syncHost) Meta() sdk.Meta { return sdk.Meta{} }
func (h *syncHost) say(fn string, args []any) {
	h.mu.Lock()
	h.said = append(h.said, fmt.Sprint(append([]any{fn}, args...)...))
	h.mu.Unlock()
}
func (h *syncHost) Call(_ context.Context, fn string, args ...any) (any, error) {
	h.say(fn, args)
	switch fn {
	case "goda_pm#util#_get_plugins":
		return h.plugins, nil
	case "expand":
		return args[0], nil
	case "isdirectory", "has":
		return int64(0), nil
	}
	return nil, nil
}
func (h *syncHost) Notify(_ context.Context, fn string, args ...any) error {
	h.say(fn, args)
	if fn == "goda_pm#_done" {
		h.done <- fmt.Sprint(args[2])
	}
	return nil
}
func (h *syncHost) Eval(_ context.Context, expr string) (any, error) {
	if strings.HasPrefix(expr, "#{base_path") {
		return map[string]any{"base_path": h.base, "name": "test"}, nil
	}
	return nil, nil
}
func (*syncHost) Cmd(context.Context, string) error { return nil }

// run runs the action of the installer for the plugin name: what was said.
func (h *syncHost) run(t *testing.T, action, name string) string {
	t.Helper()
	s, err := pm.New().AddExt(installer.New(installer.Params{})).
		AddProtocol(git.New(git.Params{})).AddProtocol(&httpproto.Protocol{}).
		SetConfig(func(context.Context, *pm.ConfigArgs) (*pm.ConfigReturn, error) {
			return &pm.ConfigReturn{}, nil
		}).Server()
	if err != nil {
		t.Fatal(err)
	}
	h.done, h.said = make(chan string, 1), nil
	if _, err := s.Handlers()["extAction"](t.Context(), h,
		[]any{"installer", action, map[string]any{"names": []any{name}}, int64(1)}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-h.done:
		// The state is not made after an update: there is no runtime here.
	case <-time.After(time.Minute):
		t.Fatalf("%s: not done", action)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return strings.Join(h.said, "\n")
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit writes the file name in the repository dir, and commits it.
func commit(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-q", "-m", name)
}

// A local plugin is not reinstalled: its directory is the user's own.
func TestReinstallLocal(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "work.vim")
	if err := os.WriteFile(file, []byte("work"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []map[string]any{
		{"name": "mine", "path": dir, "local": true, "protocol": "git", "repo": dir},
		{"name": "mine", "path": dir},
	} {
		h := &syncHost{base: t.TempDir(), plugins: []any{p}}
		said := h.run(t, "reinstall", "mine")
		if _, err := os.Stat(file); err != nil {
			t.Fatalf("%v: %v\n%s", p, err, said)
		}
	}
}

// A plugin of the revision of a tag is updated, when its branch is not main.
func TestUpdateRev(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip(err)
	}
	remote, base := t.TempDir(), t.TempDir()
	for i, kv := range [][2]string{
		{"user.name", "t"}, {"user.email", "t@example.com"}, {"commit.gpgsign", "false"},
		{"url." + filepath.ToSlash(remote) + ".insteadOf", "https://github.com/u/plug.git"},
	} {
		t.Setenv(fmt.Sprintf("GIT_CONFIG_KEY_%d", i), kv[0])
		t.Setenv(fmt.Sprintf("GIT_CONFIG_VALUE_%d", i), kv[1])
	}
	t.Setenv("GIT_CONFIG_COUNT", "4")
	gitRun(t, remote, "init", "-q", "-b", "master")
	commit(t, remote, "one")
	gitRun(t, remote, "tag", "v1.0")
	path := filepath.Join(base, "plug")
	h := &syncHost{base: base, plugins: []any{map[string]any{"name": "plug", "path": path,
		"repo": "u/plug", "protocol": "git", "rev": "v*"}}}
	said := h.run(t, "install", "plug")
	if got := gitRun(t, path, "describe", "--tags"); got != "v1.0" {
		t.Fatalf("installed %s\n%s", got, said)
	}
	commit(t, remote, "two")
	gitRun(t, remote, "tag", "v2.0")
	said = h.run(t, "update", "plug")
	if got := gitRun(t, path, "describe", "--tags"); got != "v2.0" {
		t.Errorf("updated to %s", got)
	}
	if strings.Contains(said, "Failed plugins") {
		t.Errorf("%s", said)
	}
}

// The hooks of a plugin of the protocol http are called when it is
// installed, and when its rev is changed.
func TestInstallHTTP(t *testing.T) {
	archive := func(name string) []byte {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		f, _ := w.Create("plug/" + name)
		_, _ = f.Write([]byte(name))
		w.Close()
		return b.Bytes()
	}
	var data []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(data) }))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "plug")
	for _, tt := range []struct{ action, name string }{{"install", "one"}, {"update", "two"}} {
		data = archive(tt.name)
		sum := sha1.Sum(data)
		h := &syncHost{base: t.TempDir(), plugins: []any{map[string]any{"name": "plug", "path": path,
			"repo": srv.URL + "/plug.zip", "protocol": "http", "rev": hex.EncodeToString(sum[:]),
			"hook_post_update": "echo"}}}
		said := h.run(t, tt.action, "plug")
		if _, err := os.Stat(filepath.Join(path, tt.name)); err != nil {
			t.Fatalf("%s: %v\n%s", tt.action, err, said)
		}
		if !strings.Contains(said, "post_update") {
			t.Errorf("%s: hook_post_update is not called:\n%s", tt.action, said)
		}
		// Again: nothing changed.
		if said := h.run(t, "update", "plug"); strings.Contains(said, "post_update") {
			t.Errorf("%s again: hook_post_update is called:\n%s", tt.action, said)
		}
	}
}
