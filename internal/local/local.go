// Package local handles explicit files and installed programs, without a shell.
package local

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var private = regexp.MustCompile(`(?i)(^|[./\\_-])(env|credentials?|secrets?|passwd|passwords?|auth|api[_-]?key|private[_-]?key|access[_-]?token|tokens?|id_rsa|id_ed25519|cookies?|keyring|config|settings|netrc|npmrc|piprc|pem|p12|key|pfx|jks|kdbx|ppk)([./\\_-]|$)|凭证|密码|密钥`)
var Denied = errors.New("expected an explicit non-sensitive local file")

var foldI = strings.NewReplacer("İ", "i", "ı", "i")

func Private(s string) bool {
	return private.MatchString(foldI.Replace(s))
}
func Allowed(s string) bool {
	return s != "" && !strings.ContainsAny(s, "\r\n") &&
		!strings.HasPrefix(strings.ReplaceAll(s, "\\", "/"), "//") &&
		!strings.Contains(s, "://") && !strings.Contains(s[len(filepath.VolumeName(s)):], ":") && !Private(s)
}

// File checks both the requested and resolved name before opening a regular file.
func File(name string) (string, error) {
	if !Allowed(name) {
		return "", Denied
	}
	abs, err := filepath.Abs(name)
	if err != nil || !Allowed(abs) {
		return "", Denied
	}
	path, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	if !Allowed(path) {
		return "", Denied
	}
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", Denied
	}
	return path, nil
}

// Program skips empty, relative and current-directory PATH entries.
func Program(name string) string {
	cwd, err := os.Stat(".")
	if err != nil {
		return ""
	}
	var alias string
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(d) {
			continue
		}
		st, err := os.Stat(d)
		if err != nil || os.SameFile(cwd, st) {
			continue
		}
		p, err := exec.LookPath(filepath.Join(d, name))
		if err != nil {
			continue
		}
		ext := strings.ToLower(filepath.Ext(p))
		if ext == ".cmd" || ext == ".bat" {
			continue
		}
		if strings.EqualFold(filepath.Base(d), "WindowsApps") && strings.HasPrefix(name, "python") {
			alias = p
			continue
		}
		return p
	}
	return alias
}
