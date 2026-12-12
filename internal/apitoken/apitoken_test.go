package apitoken

import (
	"bytes"
	"strings"
	"testing"
)

func TestGenerate(t *testing.T) {
	tok, display, hash, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(tok, "jp_") || len(tok) != 3+43 {
		t.Fatalf("formato inesperado: %q (len %d)", tok, len(tok))
	}
	if !IsAPIToken(tok) {
		t.Fatal("token gerado deveria passar em IsAPIToken")
	}
	if display != tok[:11] || len(display) != 11 {
		t.Fatalf("display = %q, quer os 11 primeiros caracteres", display)
	}
	if !bytes.Equal(hash, Hash(tok)) || len(hash) != 32 {
		t.Fatal("hash deve ser o SHA-256 do token")
	}
	if bytes.Contains(hash, []byte(tok)) {
		t.Fatal("hash não pode conter o token")
	}

	tok2, _, hash2, _ := Generate()
	if tok2 == tok || bytes.Equal(hash, hash2) {
		t.Fatal("dois tokens gerados não podem ser iguais")
	}
}

func TestIsAPIToken(t *testing.T) {
	ok, _, _, _ := Generate()
	cases := map[string]bool{
		ok:                                    true,
		"":                                    false,
		"jp_":                                 false,
		"jp_curto":                            false,
		"eyJhbGciOiJIUzI1NiJ9.e30.abc":        false,
		"xx_" + ok[3:]:                        false,
		ok + "a":                              false,
		"jp_" + strings.Repeat("!", 43):       false,
		"jp_" + strings.Repeat("a", 42) + "=": false,
	}
	for in, want := range cases {
		if got := IsAPIToken(in); got != want {
			t.Errorf("IsAPIToken(%q) = %v, quer %v", in, got, want)
		}
	}
}

func TestReadOnlyAllowed(t *testing.T) {
	cases := []struct {
		method, path string
		want         bool
	}{
		// Liberado: leitura das vagas
		{"GET", "/jobs", true},
		{"HEAD", "/jobs", true},
		{"GET", "/jobs/123", true},
		{"GET", "/jobs/123/application", true},
		{"GET", "/jobs/123/resumes", true},
		{"GET", "/discovery/jobs", true},
		{"GET", "/discovery/jobs/abc", true},
		{"GET", "/discovery/status", true},
		{"GET", "/applications", true},
		{"GET", "/auto-select/runs/abc", true},
		{"GET", "/users/me/career", true},
		{"HEAD", "/users/me/career", true},

		// Escrita: nunca
		{"POST", "/jobs", false},
		{"PUT", "/jobs/123", false},
		{"DELETE", "/jobs/123", false},
		{"PATCH", "/jobs/123", false},
		{"POST", "/discovery/refresh", false},
		{"POST", "/discovery/jobs/abc/dismiss", false},
		{"POST", "/jobs/123/application/events", false},
		{"POST", "/auto-select/runs", false},
		{"OPTIONS", "/jobs", false},

		// Fora das áreas liberadas
		{"GET", "/users/me", false},
		{"GET", "/users/me/api-tokens", false},
		{"GET", "/users/me/experiences", false},
		{"GET", "/users/me/skills", false},
		{"GET", "/users/me/links", false},
		{"GET", "/users/me/career/x", false},
		{"GET", "/users/me/careerx", false},
		{"POST", "/users/me/career", false},
		{"PUT", "/users/me/career", false},
		{"DELETE", "/users/me/career", false},
		{"PUT", "/users/me/profile", false},
		{"POST", "/users/me/experiences", false},
		{"GET", "/me", false},
		{"GET", "/admin/users", false},
		{"GET", "/admin/ai-settings", false},
		{"GET", "/security/events", false},
		{"GET", "/filters", false},
		{"GET", "/auto-select", false},
		{"GET", "/linkedin/searches", false},
		{"GET", "/jobs/events", false},
		{"GET", "/", false},
		{"GET", "", false},

		// Prefixo parecido não vale
		{"GET", "/jobsx", false},
		{"GET", "/applications-admin", false},
		{"GET", "/discoveryx/jobs", false},
		{"GET", "/auto-select/runsx", false},

		// Tentativas de escapar da lista
		{"GET", "/jobs/../admin/users", false},
		{"GET", "/jobs/./1", false},
		{"GET", "/jobs//1", false},
		{"GET", "/jobs/", false},
		{"GET", "//jobs", false},
	}
	for _, c := range cases {
		if got := ReadOnlyAllowed(c.method, c.path); got != c.want {
			t.Errorf("ReadOnlyAllowed(%s %q) = %v, quer %v", c.method, c.path, got, c.want)
		}
	}
}
