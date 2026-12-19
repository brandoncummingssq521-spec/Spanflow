package peek

import (
	"spanflow/internal/local"

	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const usage = `spanflow find TEXT FILE...       literal, case-sensitive, +/- 2 lines
spanflow lines FILE:FROM-TO...   1-based inclusive
spanflow json FILE /pointer...   selected values in request order
spanflow hash FILE...            bytes SHA256 path`
const limit = 32 << 20

var denied = local.Denied

func openLocal(name, mode string) (*os.File, error) {
	path, err := local.File(name)
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(path))
	if mode == "json" && ext != ".json" {
		return nil, denied
	}
	if mode == "text" && !strings.Contains("|.py|.pyi|.go|.rs|.java|.c|.h|.cpp|.hpp|.cs|.js|.jsx|.ts|.tsx|.mjs|.cjs|.vue|.css|.html|.ps1|.sh|.cmd|.md|.txt|.log|", "|"+ext+"|") {
		return nil, denied
	}
	return os.Open(path)
}

func read(name, mode string) ([]byte, error) {
	f, err := openLocal(name, mode)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src := io.LimitReader(f, limit+1)
	var data []byte
	if mode == "text" {
		// Reserve space for a final EOF read. Still enforce the limit if the
		// file grows or shrinks after Stat.
		var buf bytes.Buffer
		if st, e := f.Stat(); e == nil && st.Size() <= limit {
			buf.Grow(int(st.Size()) + bytes.MinRead)
		}
		_, err = buf.ReadFrom(src)
		data = buf.Bytes()
	} else {
		data, err = io.ReadAll(src)
	}
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, errors.New("text exceeds 32 MiB")
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, errors.New("expected UTF-8 text")
	}
	return bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), nil
}

func digest(w io.Writer, name string) error {
	f, err := openLocal(name, "hash")
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%d %x %s\n", n, h.Sum(nil), name)
	return err
}

// A single invocation can request several consecutive spans of one file.
// Keep at most that file, and never share a snapshot across invocations.
type lineFile struct {
	name  string
	data  []byte
	total int
}

func (f *lineFile) load(name string) error {
	if name == f.name {
		return nil
	}
	*f = lineFile{}
	b, err := read(name, "text")
	if err != nil {
		return err
	}
	if bytes.IndexByte(b, '\r') >= 0 {
		b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
		if bytes.IndexByte(b, '\r') >= 0 {
			return errors.New("expected LF or CRLF")
		}
	}
	n := bytes.Count(b, []byte{'\n'})
	if n > 1000000 {
		return errors.New("over one million newlines")
	}
	if len(b) > 0 && b[len(b)-1] != '\n' {
		n++
	}
	*f = lineFile{name, b, n}
	return nil
}

// Skip whole blocks for late ranges without allocating a string per line.
func afterLines(data []byte, n int) []byte {
	const block = 16384
	for n > 0 && len(data) >= block {
		k := bytes.Count(data[:block], []byte{'\n'})
		if k >= n {
			break
		}
		n -= k
		data = data[block:]
	}
	for ; n > 0; n-- {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			return data[len(data):]
		}
		data = data[i+1:]
	}
	return data
}

func (f *lineFile) slice(w io.Writer, spec string) error {
	i := strings.LastIndexByte(spec, ':')
	if i <= 0 {
		return errors.New("expected FILE:FROM-TO")
	}
	name := spec[:i]
	a, b, ok := strings.Cut(spec[i+1:], "-")
	lo, e1 := strconv.Atoi(a)
	hi, e2 := strconv.Atoi(b)
	if !ok || e1 != nil || e2 != nil || lo < 1 || lo > hi {
		return errors.New("invalid line range")
	}
	if err := f.load(name); err != nil {
		return err
	}
	if lo > f.total {
		return fmt.Errorf("start past end of file (%d lines)", f.total)
	}
	hi = min(hi, f.total)
	start := afterLines(f.data, lo-1)
	end := afterLines(start, hi-lo+1)
	body := bytes.TrimSuffix(start[:len(start)-len(end)], []byte{'\n'})
	_, err := fmt.Fprintf(w, "%s:%d-%d/%d\n%s\n", name, lo, hi, f.total, body)
	return err
}

// Output each line once. A range header plus the match numbers replaces
// repeated filenames and per-line numbering. Never truncate matching text.
func find(w io.Writer, name, term string) (bool, error) {
	var file lineFile
	if err := file.load(name); err != nil {
		return false, err
	}
	if file.total == 0 {
		return false, nil
	}
	data := strings.Split(strings.TrimSuffix(string(file.data), "\n"), "\n")
	start, end := -1, -1
	var hits []string
	flush := func() error {
		_, err := fmt.Fprintf(w, "%s:%d-%d @%s\n%s\n", name, start+1, end, strings.Join(hits, ","), strings.Join(data[start:end], "\n"))
		return err
	}
	for i, line := range data {
		if !strings.Contains(line, term) {
			continue
		}
		if start < 0 || i-2 > end {
			if start >= 0 {
				if err := flush(); err != nil {
					return false, err
				}
			}
			start = max(0, i-2)
			hits = nil
		}
		end = min(len(data), i+3)
		hits = append(hits, strconv.Itoa(i+1))
	}
	if start < 0 {
		return false, nil
	}
	return true, flush()
}

var badEscape = regexp.MustCompile("~([^01]|$)")
var unescape = strings.NewReplacer("~1", "/", "~0", "~")

func lookup(value any, pointer string) (any, error) {
	if !strings.HasPrefix(pointer, "/") || badEscape.MatchString(pointer) {
		return nil, errors.New("expected JSON Pointer starting with /")
	}
	for _, part := range strings.Split(pointer[1:], "/") {
		key := unescape.Replace(part)
		if local.Private(key) {
			return nil, denied
		}
		switch x := value.(type) {
		case map[string]any:
			var ok bool
			if value, ok = x[key]; !ok {
				return nil, errors.New("field not found")
			}
		case []any:
			i, err := strconv.Atoi(key)
			if err != nil || i < 0 || i >= len(x) || strconv.Itoa(i) != key {
				return nil, errors.New("invalid array index")
			}
			value = x[i]
		default:
			return nil, errors.New("expected array or object")
		}
	}
	return value, nil
}

// Also reject private field names nested inside a selected object.
func safeValue(value any) bool {
	switch x := value.(type) {
	case map[string]any:
		for k, v := range x {
			if local.Private(k) || !safeValue(v) {
				return false
			}
		}
	case []any:
		for _, v := range x {
			if !safeValue(v) {
				return false
			}
		}
	}
	return true
}

func selectJSON(w io.Writer, args []string) error {
	data, err := read(args[0], "json")
	if err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var root any
	if err = d.Decode(&root); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("trailing JSON data")
	}
	var result []any
	for i, p := range args[1:] {
		x, err := lookup(root, p)
		if err != nil {
			return fmt.Errorf("field %d: %w", i+1, err)
		}
		if !safeValue(x) {
			return denied
		}
		result = append(result, x)
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(result)
}

func run(out, stderr io.Writer, args []string) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, usage)
		return 0
	}
	if len(args) < 2 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	op, files := args[0], args[1:]
	var term string
	switch op {
	case "find", "json":
		if len(files) < 2 || files[0] == "" {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		if op == "json" {
			if err := selectJSON(out, files); err != nil {
				fmt.Fprintln(stderr, err)
				return 2
			}
			return 0
		}
		term, files = files[0], files[1:]
	case "hash", "lines":
	default:
		fmt.Fprintln(stderr, usage)
		return 2
	}
	rc := 0
	if op == "find" {
		rc = 1
	}
	var file lineFile
	for i, name := range files {
		var err error
		switch op {
		case "find":
			var hit bool
			hit, err = find(out, name, term)
			if hit && rc == 1 {
				rc = 0
			}
		case "lines":
			err = file.slice(out, name)
		case "hash":
			err = digest(out, name)
		}
		if err != nil {
			fmt.Fprintf(stderr, "file %d: %v\n", i+1, err)
			rc = 2
		}
	}
	return rc
}

func Run(args []string) int {
	if len(args) > 2 && args[0] == "lines" {
		out := bufio.NewWriterSize(os.Stdout, 8192)
		rc := run(out, os.Stderr, args)
		if err := out.Flush(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		return rc
	}
	return run(os.Stdout, os.Stderr, args)
}
