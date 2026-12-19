package local

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRejectSensitiveTarget(t *testing.T) {
	d := t.TempDir()
	target := filepath.Join(d, "credentials")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "file.txt"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(d, "sample")
	if err := os.Symlink(target, alias); err != nil {
		if runtime.GOOS != "windows" {
			t.Fatal(err)
		}
		// Local NTFS junctions exercise the resolved-path check even when
		// file symlinks need developer mode or administrator rights.
		cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), "/d", "/c", "mklink", "/J", "sample", "credentials")
		cmd.Dir = d
		if output, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("junction: %v %s", e, output)
		}
	}
	if _, err := File(filepath.Join(alias, "file.txt")); err != Denied {
		t.Fatal("unexpected access via link")
	}
}
func TestSearchPath(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", cwd+string(os.PathListSeparator)+".")
	if Program("local-fake") != "" {
		t.Fatal("unexpected tool")
	}
	d := t.TempDir()
	p := filepath.Join(d, "local-fake")
	if runtime.GOOS == "windows" {
		p += ".exe"
	}
	if err := os.WriteFile(p, nil, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", d)
	if Program("local-fake") != p {
		t.Fatal("explicit PATH entry not found")
	}
}
