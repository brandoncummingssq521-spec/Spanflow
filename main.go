// Spanflow dispatches native commands directly. Only the three Python
// commands start the optional interpreter. No extracted helper files.
package main

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"spanflow/internal/check"
	"spanflow/internal/local"
	"spanflow/internal/media"
	"spanflow/internal/peek"
)

const version = "0.1.0"

//go:embed internal/python/workflows.py
var workflows []byte

const usage = `Spanflow 0.1.0 | concise local context for coding agents

  spanflow start [DIR] [--brief]        Project entries, status, Git changes
  spanflow code FILE SYMBOL...          Python definitions, default 80 lines
  spanflow find TEXT FILE...            Literal matches and two lines each side
  spanflow lines FILE:FROM-TO...        Inclusive 1-based line ranges
  spanflow json FILE /POINTER...        Ordered JSON values
  spanflow hash FILE...                 Bytes, SHA-256 and path
  spanflow check [--isolated] [--keep] FILE...   Ruff summary and raw report
  spanflow media FILE...                Local stream metadata via ffprobe
  spanflow vault-check DIR [--write-index]     Markdown wiki links
  spanflow doctor                       Locate optional tools
  spanflow version

start, code and vault-check use Python 3.11+. See README for output and exit codes.`

func python() string {
	if p := os.Getenv("SPANFLOW_PYTHON"); p != "" {
		if !filepath.IsAbs(p) {
			return ""
		}
		return p
	}
	names := []string{"python3", "python"}
	if runtime.GOOS == "windows" {
		names = []string{"python", "python3"}
	}
	for _, name := range names {
		if p := local.Program(name); p != "" {
			return p
		}
	}
	return ""
}

func runPython(args []string) int {
	p := python()
	if p == "" {
		fmt.Fprintln(os.Stderr, "Python 3.11+ required. Set SPANFLOW_PYTHON to its absolute path.")
		return 2
	}
	cmd := exec.Command(p, append([]string{"-ISB", "-X", "utf8", "-"}, args...)...)
	cmd.Stdin = bytes.NewReader(workflows)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), "SPANFLOW_GIT_PATH="+local.Program("git"))
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode()
		}
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	return 0
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	if args[0] == "version" || args[0] == "--version" {
		fmt.Println(version)
		return 0
	}
	if args[0] == "doctor" {
		for _, name := range []string{"python", "git", "ruff", "ffprobe"} {
			p := local.Program(name)
			if name == "python" {
				p = python()
			}
			if p == "" {
				p = "(not found)"
			}
			fmt.Printf("%-8s %s\n", name, p)
		}
		return 0
	}
	if args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		fmt.Println(usage)
		return 0
	}
	switch args[0] {
	case "start", "code", "vault-check":
		return runPython(args)
	case "find", "lines", "hash", "json", "media", "check":
		if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
			fmt.Println(usage)
			return 0
		}
		switch args[0] {
		case "media":
			return media.Run(args[1:])
		case "check":
			return check.Run(args[1:])
		default:
			return peek.Run(args)
		}
	}
	fmt.Fprintln(os.Stderr, usage)
	return 2
}

func main() { os.Exit(run(os.Args[1:])) }
