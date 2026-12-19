package check

import (
	"spanflow/internal/local"

	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"strings"
	"time"
)

type options struct {
	files          []string
	isolated, keep bool
}

func parse(args []string) (options, bool) {
	var o options
	seen := make(map[string]bool)
	positional := false
	for _, a := range args {
		if !positional {
			switch a {
			case "--":
				positional = true
				continue
			case "--isolated":
				o.isolated = true
				continue
			case "--keep":
				o.keep = true
				continue
			}
			if strings.HasPrefix(a, "-") {
				return o, false
			}
		}
		p, err := local.File(a)
		if err != nil {
			return o, false
		}
		ext := strings.ToLower(filepath.Ext(p))
		if (ext != ".py" && ext != ".pyi") || len(filepath.Base(p)) == len(ext) {
			return o, false
		}
		key := p
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if !seen[key] {
			o.files = append(o.files, p)
			seen[key] = true
		}
	}
	return o, len(o.files) > 0
}

type diagnostic struct {
	Code, Filename, Message string
	Location                struct{ Row, Column int }
	Fix                     *struct{ Applicability string }
}
type group struct {
	N       int      `json:"n"`
	At      []string `json:"at"`
	Example string   `json:"example"`
}
type summary struct {
	Issues  int               `json:"issues"`
	Fixes   map[string]int    `json:"fixes"`
	Rules   map[string]*group `json:"rules"`
	Omitted int               `json:"omitted"`
}
type report struct {
	RC     int     `json:"rc"`
	Raw    string  `json:"raw,omitempty"`
	Stderr *string `json:"stderr,omitempty"`
	*summary
}

func clip(s string, n int) string {
	r := []rune(s)
	return string(r[:min(n, len(r))])
}

func summarize(raw []byte, cwd string) (*summary, error) {
	var rows []diagnostic
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	s := &summary{len(rows), map[string]int{}, map[string]*group{}, 0}
	for _, r := range rows {
		id := r.Code
		if id == "" {
			id = "unknown"
		}
		g := s.Rules[id]
		if g == nil {
			g = &group{Example: clip(r.Message, 160)}
			s.Rules[id] = g
		}
		g.N++
		if len(g.At) < 5 {
			name := r.Filename
			if rel, err := filepath.Rel(cwd, name); err == nil {
				name = rel
			}
			g.At = append(g.At, fmt.Sprintf("%s:%d:%d", name, r.Location.Row, r.Location.Column))
		} else {
			s.Omitted++
		}
		if r.Fix != nil {
			k := r.Fix.Applicability
			if k == "" {
				k = "unknown"
			}
			s.Fixes[k]++
		}
	}
	return s, nil
}

func emit(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		os.Exit(2)
	}
}

func fail(kind string, err error) int {
	emit(map[string]string{"error": kind, "detail": clip(err.Error(), 220)})
	return 2
}

func check(exe, cwd string, o options) int {
	args := []string{"check", "--no-cache", "--output-format=json"}
	if o.isolated {
		args = append(args, "--isolated")
	}
	args = append(args, "--")
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, append(args, o.files...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if ctx.Err() != nil {
		emit(map[string]string{"error": "timeout"})
		return 124
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return fail("OSError", err)
	}
	r := report{RC: cmd.ProcessState.ExitCode()}
	if r.RC != 0 || stderr.Len() > 0 || o.keep || string(bytes.TrimSpace(raw)) != "[]" {
		dir, err := os.MkdirTemp("", "spanflow-ruff-")
		if err != nil {
			return fail("OSError", err)
		}
		r.Raw = filepath.Join(dir, "ruff.json")
		if err = os.WriteFile(r.Raw, raw, 0600); err != nil {
			return fail("OSError", err)
		}
		if stderr.Len() > 0 {
			if err = os.WriteFile(filepath.Join(dir, "stderr.txt"), stderr.Bytes(), 0600); err != nil {
				return fail("OSError", err)
			}
			s := clip(strings.TrimSpace(stderr.String()), 300)
			r.Stderr = &s
		}
	}
	if r.RC == 0 || r.RC == 1 {
		r.summary, err = summarize(raw, cwd)
		if err != nil {
			return fail("JSONDecodeError", err)
		}
	}
	emit(r)
	return r.RC
}

func Run(args []string) int {
	o, ok := parse(args)
	if !ok {
		return fail("ValueError", errors.New("expected [--isolated] [--keep] [--] non-sensitive .py or .pyi files"))
	}
	cwd, err := os.Getwd()
	if err != nil {
		return fail("OSError", err)
	}
	exe := local.Program("ruff")
	if exe == "" {
		return fail("FileNotFoundError", errors.New("ruff not found on PATH"))
	}
	return check(exe, cwd, o)
}
