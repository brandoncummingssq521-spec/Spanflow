package check

import (
	"spanflow/internal/local"

	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSimple(t *testing.T) {
	for _, s := range []string{"", "https://example.invalid/a.py", "//host/share/a.py", "file.py:ads", "api_key.py", "İd_rsa.py", "x/密码.py"} {
		if local.Allowed(s) {
			t.Error(s)
		}
	}
}
func TestParse(t *testing.T) {
	p := filepath.Join(t.TempDir(), "测试 A.pyi")
	if err := os.WriteFile(p, []byte("x: int"), 0600); err != nil {
		t.Fatal(err)
	}
	o, ok := parse([]string{"--isolated", p, p, "--keep"})
	if !ok || !o.keep || !o.isolated || len(o.files) != 1 {
		t.Fatal(o, ok)
	}
	for _, args := range [][]string{nil, {"-h"}, {p, "--is"}, {p, "missing.py"}} {
		if _, ok := parse(args); ok {
			t.Fatal(args)
		}
	}
}

func TestReport(t *testing.T) {
	dir := t.TempDir()
	rows := make([]diagnostic, 7)
	for i := range rows {
		rows[i].Message = strings.Repeat("例", 200)
		rows[i].Filename = filepath.Join(dir, "源.py")
		rows[i].Location.Row = i + 1
	}
	rows[6].Filename = filepath.Join(dir, "other.py")
	rows[6].Code = "OTHER"
	raw, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	s, err := summarize(raw, dir)
	if err != nil {
		t.Fatal(err)
	}
	g := s.Rules["unknown"]
	if s.Issues != 7 || s.Omitted != 1 || g.N != 6 || len([]rune(g.Example)) != 160 || g.At[4] != "源.py:5:0" || s.Rules["OTHER"].At[0] != "other.py:7:0" {
		t.Fatal(s, g)
	}
	if _, err := summarize([]byte("{"), "."); err == nil {
		t.Fatal("invalid JSON accepted")
	}
}
