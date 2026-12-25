package git

import (
	"context"
	"slices"
	"testing"

	"github.com/Shougo/goda-pm.vim/pm"
)

func TestGitURL(t *testing.T) {
	tests := []struct{ repo, want string }{
		{"Shougo/dpp.vim", "https://github.com/Shougo/dpp.vim.git"},
		{"gitlab.com/user/repo", "https://gitlab.com/user/repo.git"},
		{"git@github.com:user/repo.git", "git@github.com:user/repo.git"},
		{"https://example.com/user/repo", "https://example.com/user/repo.git"},
		{"https://git.sr.ht/~user/repo", "https://git.sr.ht/~user/repo"},
		{"ftp://example.com/user/repo", ""},
		{"repo", ""},
	}
	for _, tt := range tests {
		if got := GitURL(tt.repo, "github.com", "https"); got != tt.want {
			t.Errorf("GitURL(%q) = %q, want %q", tt.repo, got, tt.want)
		}
	}
	if got := GitURL("user/repo", "github.com", "ssh"); got != "git@github.com:user/repo.git" {
		t.Errorf("ssh: %q", got)
	}
}

func TestNewParams(t *testing.T) {
	g := New(Params{CloneDepth: 1, EnableSSLVerify: new(false)})
	p, err := g.params(pm.ProtocolArgs{Params: pm.Params{"commandPath": "git2"}})
	if err != nil {
		t.Fatal(err)
	}
	// The zero fields are the defaults.
	if p.CloneDepth != 1 || p.CommandPath != "git2" || p.DefaultHubSite != "github.com" || *p.EnableSSLVerify {
		t.Errorf("params %+v", p)
	}
	if !slices.Contains(initArgs(p), "http.sslVerify=false") {
		t.Errorf("initArgs %q", initArgs(p))
	}
	if p, err := (&Protocol{}).params(pm.ProtocolArgs{}); err != nil || slices.Contains(initArgs(p), "http.sslVerify=false") || p.CommandPath != "git" {
		t.Errorf("the defaults %+v %v", p, err)
	}
	if _, err := g.URL(context.Background(), pm.ProtocolArgs{Params: pm.Params{"cloneDepht": 1}}); err == nil {
		t.Error("an unknown param is accepted")
	}
}

func TestDetectBrowseURL(t *testing.T) {
	for repo, want := range map[string]string{
		"git@git.sr.ht:~user/name":  "https://git.sr.ht/~user/name",
		"git@github.com:user/name":  "https://github.com/user/name",
		"https://git.sr.ht/~u/name": "https://git.sr.ht/~u/name",
	} {
		got, err := New(Params{}).Detect(t.Context(), pm.ProtocolArgs{Plugin: pm.Plugin{"repo": repo}})
		if err != nil || got.String("url") != want {
			t.Errorf("%s: got %q %v, want %q", repo, got.String("url"), err, want)
		}
	}
}
