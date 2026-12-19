package peek

import (
	"spanflow/internal/local"

	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sample(t *testing.T, name, data string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(f, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return f
}
func invoke(t *testing.T, want int, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	got := run(&out, &stderr, args)
	if got != want || (got == 2) != (stderr.Len() != 0) {
		t.Fatalf("rc=%d, stdout=%q, stderr=%q", got, out.String(), stderr.String())
	}
	return out.String()
}
func TestFind(t *testing.T) {
	f := sample(t, "样本 & A.py", "\ufeff[.\r\n\r\n三\r\n[.\r\n5\r\n6\r\n7\r\n8\r\n9\r\n[.")
	want := f + ":1-6 @1,4\n[.\n\n三\n[.\n5\n6\n" + f + ":8-10 @10\n8\n9\n[.\n"
	if got := invoke(t, 0, "find", "[.", f); got != want {
		t.Fatalf("%q", got)
	}
	invoke(t, 1, "find", "missing", f)
	invoke(t, 2, "find", "", f)
	if invoke(t, 2, "find", "[.", f+".missing", f) != want {
		t.Fatal("lost valid result")
	}
}
func TestLines(t *testing.T) {
	f := sample(t, "段落.md", "A\n\nB\n")
	want := f + ":1-2/3\nA\n\n" + f + ":3-3/3\nB\n"
	if got := invoke(t, 0, "lines", f+":1-2", f+":3-8"); got != want {
		t.Fatal(got)
	}
	for _, s := range []string{":2-1", ":0-1", ":X", ":4-5"} {
		invoke(t, 2, "lines", f+s)
	}
	for _, s := range []string{"\xff", "\x00", "A\rB", ""} {
		invoke(t, 2, "lines", sample(t, "invalid.txt", s)+":1-2")
	}
}
func TestRangeBoundaries(t *testing.T) {
	for _, sep := range []string{"\n", "\r\n"} {
		for _, end := range []string{"", "尾行"} {
			// First newline at a block boundary, empty lines, a line longer
			// than a block, and ranges in non-monotonic order.
			text := strings.Repeat("x", 16383) + "\n\n" + strings.Repeat("行", 12000) + "\n" + strings.Repeat("0123456789\n", 4100) + end
			f := sample(t, "长 & 文件.txt", "\ufeff"+strings.ReplaceAll(text, "\n", sep))
			lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
			args := []string{"lines"}
			var want strings.Builder
			for _, pair := range [][2]int{{4000, 5000}, {2, 2}, {1, 3}, {4, 12}, {1630, 3123}, {2, 3}, {len(lines), len(lines)}} {
				a, b := pair[0], pair[1]
				args = append(args, fmt.Sprintf("%s:%d-%d", f, a, b))
				b = min(b, len(lines))
				fmt.Fprintf(&want, "%s:%d-%d/%d\n%s\n", f, a, b, len(lines), strings.Join(lines[a-1:b], "\n"))
			}
			if invoke(t, 0, args...) != want.String() {
				t.Fatal("range mismatch")
			}
			if err := os.WriteFile(f, []byte("fresh\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if invoke(t, 2, "lines", f+":1-2", f+":3-4", f+":1-1") != strings.Repeat(f+":1-1/1\nfresh\n", 2) {
				t.Fatal("stale or lost output")
			}
		}
	}
}
func TestLineLimit(t *testing.T) {
	f := sample(t, "行数.txt", strings.Repeat("\n", 1000000))
	if invoke(t, 0, "lines", f+":1000000-1000000") != f+":1000000-1000000/1000000\n\n" {
		t.Fatal("last blank line")
	}
	invoke(t, 2, "lines", sample(t, "过长.txt", strings.Repeat("\n", 1000001))+":1-1")
}
func TestJSON(t *testing.T) {
	f := sample(t, "结构.json", "\ufeff{\"中\":[9007199254740993,null],\"a/b\":{\"~\":1.00},\"meta\":{\"password\":null}}")
	got := invoke(t, 0, "json", f, "/中/1", "/a~1b/~0", "/中/0", "/中/1")
	if got != "[null,1.00,9007199254740993,null]\n" {
		t.Fatal(got)
	}
	for _, x := range []string{"/中/01", "/中/-1", "/中/2", "/missing", "/a~2", "/meta", "/中/1/x", "x"} {
		if invoke(t, 2, "json", f, "/中/0", x) != "" {
			t.Fatal("partial output")
		}
	}
	for _, s := range []string{"{} []", "{", "{\"a\":true} trailing"} {
		invoke(t, 2, "json", sample(t, "坏.json", s), "/a")
	}
}
func TestHash(t *testing.T) {
	f := sample(t, "样本.bin", "abc")
	if invoke(t, 0, "hash", f) != "3 ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad "+f+"\n" {
		t.Fatal("digest")
	}
	if err := os.WriteFile(f, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(invoke(t, 2, "hash", f, "missing.bin"), "0 e3b0c442") {
		t.Fatal("stale")
	}
}
func TestPaths(t *testing.T) {
	for _, s := range []string{"//host/share/file.py", "file.txt:stream", "https://example.invalid/file.txt", ".env", "x/api_key.md", "x/credentials.json", "x/配置密钥.txt", "x/.ssh/id_rsa", "config.json", "settings.json"} {
		if local.Allowed(s) {
			t.Fatal(s)
		}
	}
	invoke(t, 2, "hash", t.TempDir())
	invoke(t, 2, "lines", sample(t, "data.bin", "abc")+":1-1")
	invoke(t, 2)
	invoke(t, 0, "--help")
}
