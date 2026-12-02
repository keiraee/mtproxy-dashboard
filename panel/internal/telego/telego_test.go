package telego

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddUserGeneratesSecureSecretAndLink(t *testing.T) {
	c := &TelegoConfig{Secrets: map[string]string{}}
	c.TLSFronting.MaskHost = "www.microsoft.com"

	sec, err := c.AddUser("alice")
	if err != nil {
		t.Fatalf("AddUser: %v", err)
	}
	if len(sec) != 32 {
		t.Fatalf("secret len = %d, want 32 hex chars", len(sec))
	}
	link, err := c.Link("alice", "proxy.example.com", 443)
	if err != nil {
		t.Fatalf("Link: %v", err)
	}
	// ee + 32 hex + hex(mask host)
	wantPrefix := "ee" + sec
	if !strings.HasPrefix(link, "tg://proxy?server=proxy.example.com&port=443&secret="+wantPrefix) {
		t.Fatalf("unexpected link: %s", link)
	}
	maskHex := "7777772e6d6963726f736f66742e636f6d" // www.microsoft.com
	if !strings.HasSuffix(link, maskHex) {
		t.Fatalf("link must embed hex-encoded mask host, got %s", link)
	}
}

func TestAddUserRejectsBadNamesAndDup(t *testing.T) {
	c := &TelegoConfig{Secrets: map[string]string{}}
	for _, bad := range []string{"", "a b", "with.dot", strings.Repeat("x", 33)} {
		if _, err := c.AddUser(bad); err == nil {
			t.Fatalf("AddUser(%q) should fail", bad)
		}
	}
	if _, err := c.AddUser("ok-name_1"); err != nil {
		t.Fatalf("AddUser ok: %v", err)
	}
	if _, err := c.AddUser("ok-name_1"); err == nil {
		t.Fatal("duplicate AddUser should fail")
	}
}

func TestRemoveUser(t *testing.T) {
	c := &TelegoConfig{Secrets: map[string]string{"bob": "ab"}}
	if err := c.RemoveUser("bob"); err != nil {
		t.Fatalf("RemoveUser: %v", err)
	}
	if err := c.RemoveUser("bob"); err == nil {
		t.Fatal("removing twice should fail")
	}
}

func TestSaveRoundTripAndAtomic(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.toml")
	c := &TelegoConfig{path: p, Secrets: map[string]string{}}
	c.General.BindTo = "0.0.0.0:443"
	c.TLSFronting.MaskHost = "www.microsoft.com"
	if _, err := c.AddUser("alice"); err != nil {
		t.Fatal(err)
	}
	if err := c.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	c2, err := LoadConfig(p)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if c2.General.BindTo != "0.0.0.0:443" || c2.TLSFronting.MaskHost != "www.microsoft.com" {
		t.Fatalf("round trip lost fields: %+v", c2)
	}
	if len(c2.Users()) != 1 || c2.Users()[0] != "alice" {
		t.Fatalf("users = %v", c2.Users())
	}
	// 目录里不能留 tmp 残留
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".telego-") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
}
