package git

import (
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
	p := g.params(pm.ProtocolArgs{Params: pm.Params{"commandPath": "git2"}})
	// The zero fields are the defaults.
	if p.CloneDepth != 1 || p.CommandPath != "git2" || p.DefaultHubSite != "github.com" || *p.EnableSSLVerify {
		t.Errorf("params %+v", p)
	}
	if !slices.Contains(initArgs(p), "http.sslVerify=false") {
		t.Errorf("initArgs %q", initArgs(p))
	}
	if p := (&Protocol{}).params(pm.ProtocolArgs{}); slices.Contains(initArgs(p), "http.sslVerify=false") || p.CommandPath != "git" {
		t.Errorf("the defaults %+v", p)
	}
}
