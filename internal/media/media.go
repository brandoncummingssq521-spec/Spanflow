package media

import (
	"spanflow/internal/local"

	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"

	"strconv"
	"strings"
	"sync"
	"time"
)

const entries = "format=duration:stream=codec_type,codec_name,width,height,pix_fmt,duration," +
	"avg_frame_rate,r_frame_rate,sample_rate,channels:stream_disposition=attached_pic:" +
	"stream_side_data=rotation:stream_tags=rotate"

type stream struct {
	Type        string `json:"codec_type"`
	Codec       string `json:"codec_name"`
	Width       int
	Height      int
	Pix         string `json:"pix_fmt"`
	Duration    string
	Avg         string      `json:"avg_frame_rate"`
	Rate        string      `json:"r_frame_rate"`
	Hz          json.Number `json:"sample_rate"`
	Channels    int
	Disposition struct {
		Cover int `json:"attached_pic"`
	}
	Side []struct{ Rotation *float64 } `json:"side_data_list"`
	Tags struct{ Rotate string }
}

type metadata struct {
	Streams []stream
	Format  struct{ Duration string }
}

type tracks struct {
	Video int `json:"video"`
	Audio int `json:"audio"`
}

type result struct {
	I        int         `json:"i"`
	File     string      `json:"file,omitempty"`
	Size     []int       `json:"size,omitempty"`
	Video    string      `json:"video,omitempty"`
	Pix      string      `json:"pix,omitempty"`
	Ms       *int64      `json:"ms,omitempty"`
	FPS      json.Number `json:"fps,omitempty"`
	Audio    string      `json:"audio,omitempty"`
	Hz       *int        `json:"hz,omitempty"`
	Channels *int        `json:"channels,omitempty"`
	Tracks   *tracks     `json:"tracks,omitempty"`
	Error    string      `json:"error,omitempty"`
	RC       int         `json:"rc,omitempty"`
	Detail   string      `json:"detail,omitempty"`
}

// Match the reference normalizer: round positive rationals half up, never
// through an intermediate binary floating-point frame rate.
func thousandths(values ...string) int64 {
	for _, s := range values {
		if len(s) == 0 || len(s) > 40 {
			continue
		}
		q, ok := new(big.Rat).SetString(s)
		if !ok || q.Sign() <= 0 {
			continue
		}
		q.Mul(q, big.NewRat(1000, 1))
		q.Add(q, big.NewRat(1, 2))
		n := new(big.Int).Quo(q.Num(), q.Denom())
		if n.IsInt64() {
			return n.Int64()
		}
	}
	return 0
}

func normalize(m metadata, index int, name string, image bool) result {
	var v, a *stream
	var counts tracks
	for j := range m.Streams {
		s := &m.Streams[j]
		switch s.Type {
		case "video":
			if s.Disposition.Cover != 0 {
				continue
			}
			if v == nil {
				v = s
			}
			counts.Video++
		case "audio":
			if a == nil {
				a = s
			}
			counts.Audio++
		}
	}
	if a == nil && v == nil {
		return result{I: index, Error: "no audio or video streams"}
	}
	r := result{I: index, File: name}
	if v != nil {
		angle, _ := strconv.ParseFloat(v.Tags.Rotate, 64)
		for _, d := range v.Side {
			if d.Rotation != nil {
				angle = *d.Rotation
				break
			}
		}
		w, h := v.Width, v.Height
		if math.Mod(math.Abs(angle), 180) == 90 {
			w, h = h, w
		}
		r.Size = []int{w, h}
		r.Video, r.Pix = v.Codec, v.Pix
		if !image {
			ms := thousandths(m.Format.Duration, v.Duration)
			r.Ms = &ms
			fps := thousandths(v.Avg, v.Rate)
			s := strconv.FormatFloat(float64(fps)/1000, 'f', -1, 64)
			if !strings.Contains(s, ".") {
				s += ".0"
			}
			r.FPS = json.Number(s)
		}
	} else {
		ms := thousandths(m.Format.Duration, a.Duration)
		r.Ms = &ms
	}
	if a != nil {
		hz, _ := strconv.Atoi(a.Hz.String())
		r.Audio, r.Hz, r.Channels = a.Codec, &hz, &a.Channels
	}
	if counts.Video > 1 || counts.Audio > 1 {
		r.Tracks = &counts
	}
	return r
}

func filePath(s string) (string, bool, error) {
	path, err := local.File(s)
	if err != nil {
		return "", false, err
	}
	image := false
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".bmp", ".webp":
		image = true
	case ".mp4", ".mov", ".mkv", ".webm", ".avi", ".m4v", ".mp3", ".m4a", ".aac", ".flac", ".wav", ".opus", ".ogg":
	default:
		return "", false, errors.New("unsupported media type")
	}
	return path, image, nil
}

func fileError(i int, err error) result {
	kind := "ValueError"
	if errors.Is(err, os.ErrNotExist) {
		kind = "FileNotFoundError"
	} else if errors.Is(err, os.ErrPermission) {
		kind = "PermissionError"
	}
	return result{I: i, Error: kind, Detail: err.Error()}
}

func probe(exe string, index int, input string) result {
	path, image, err := filePath(input)
	if err != nil {
		return fileError(index, err)
	}
	f, err := os.Open(path)
	if err != nil {
		return fileError(index, err)
	}
	defer f.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-v", "error", "-protocol_whitelist", "fd", "-show_entries", entries, "-of", "json", "-i", "fd:")
	cmd.Stdin = f
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return result{I: index, Error: "TimeoutExpired", RC: 124}
	}
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			detail := []rune(strings.TrimSpace(string(e.Stderr)))
			return result{I: index, Error: "ffprobe", RC: e.ExitCode(), Detail: string(detail[:min(len(detail), 160)])}
		}
		return fileError(index, err)
	}
	var m metadata
	if json.Unmarshal(out, &m) != nil {
		return result{I: index, Error: "invalid ffprobe JSON"}
	}
	return normalize(m, index, filepath.Base(path), image)
}

func Run(paths []string) int {
	if len(paths) == 0 {
		fmt.Fprintln(os.Stderr, "usage: spanflow media FILE...")
		return 2
	}
	exe := local.Program("ffprobe")
	if exe == "" {
		fmt.Fprintln(os.Stderr, "ffprobe not found on PATH")
		return 2
	}
	rows := make([]result, len(paths))
	jobs := make(chan int, len(paths))
	for i := range paths {
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	for range min(len(paths), 4) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				rows[i] = probe(exe, i+1, paths[i])
			}
		}()
	}
	wg.Wait()
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(rows); err != nil {
		return 2
	}
	for _, r := range rows {
		if r.Error != "" {
			return 1
		}
	}
	return 0
}
