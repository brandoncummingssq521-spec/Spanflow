package media

import (
	"spanflow/internal/local"

	"encoding/json"
	"testing"
)

func TestNormalize(t *testing.T) {
	// Cover art, rotated stream, fractional fps and multiple tracks.
	var m metadata
	err := json.Unmarshal([]byte(`{"streams":[
    {"codec_type":"video","codec_name":"mjpeg","disposition":{"attached_pic":1}},
    {"codec_type":"video","codec_name":"h264","width":1920,"height":1080,
     "avg_frame_rate":"0/0","r_frame_rate":"30000/1001","duration":"1.2345",
     "side_data_list":[{"rotation":-90}],"tags":{"rotate":"0"}},
    {"codec_type":"audio","sample_rate":"44100","channels":2,"codec_name":"aac"},
    {"codec_type":"audio","sample_rate":"48000"}]}`), &m)
	if err != nil {
		t.Fatal(err)
	}
	got := normalize(m, 1, "test.mov", false)
	if got.Video != "h264" || got.Size[0] != 1080 || got.Size[1] != 1920 || got.FPS != "29.97" || *got.Ms != 1235 ||
		got.Tracks.Video != 1 || got.Tracks.Audio != 2 || *got.Hz != 44100 || *got.Channels != 2 {
		t.Fatal(got)
	}
	m.Streams[1].Side = nil
	m.Streams[1].Tags.Rotate = "90"
	m.Format.Duration = "2.2225"
	got = normalize(m, 3, "test2.mov", false)
	if *got.Ms != 2223 || got.Size[0] != 1080 {
		t.Fatal(got)
	}
	if r := normalize(m, 3, "photo.jpg", true); r.Ms != nil || r.FPS != "" {
		t.Fatal(r)
	}
	if r := normalize(metadata{}, 1, "empty", false); r.Error == "" {
		t.Fatal("no streams accepted")
	}
}

func TestRates(t *testing.T) {
	cases := map[string]int64{"30000/1001": 29970, "1/2000": 1, "119999/2000": 60000, "0/0": 0, "-1": 0, "N/A": 0}
	for rate, want := range cases {
		if got := thousandths(rate); got != want {
			t.Errorf("%s -> %d, want %d", rate, got, want)
		}
	}
}
func TestPaths(t *testing.T) {
	for _, name := range []string{`\\server\file.mp4`, "//server/path", "https://example.invalid/a.mp4", `C:\dir\a.wav:more.mp3`, `.env\video.mp4`, `credentials.mov`} {
		if local.Allowed(name) {
			t.Fatal("expected rejection")
		}
	}
	if !local.Allowed(`media/成片 A.mp4`) {
		t.Fatal("regular path rejected")
	}
}
