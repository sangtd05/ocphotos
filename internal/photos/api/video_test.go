package api

import "testing"

func TestCodecsPlayable(t *testing.T) {
	cases := []struct {
		name string
		json string
		want bool
	}{
		{"h264 aac", `{"streams":[{"codec_type":"video","codec_name":"h264"},{"codec_type":"audio","codec_name":"aac"}]}`, true},
		{"hevc aac", `{"streams":[{"codec_type":"video","codec_name":"hevc"},{"codec_type":"audio","codec_name":"aac"}]}`, false},
		{"vp9 opus", `{"streams":[{"codec_type":"video","codec_name":"vp9"},{"codec_type":"audio","codec_name":"opus"}]}`, true},
		{"h264 no audio", `{"streams":[{"codec_type":"video","codec_name":"h264"}]}`, true},
		{"h264 ac3", `{"streams":[{"codec_type":"video","codec_name":"h264"},{"codec_type":"audio","codec_name":"ac3"}]}`, false},
		{"audio only", `{"streams":[{"codec_type":"audio","codec_name":"aac"}]}`, false},
		{"invalid json", `not json`, false},
	}
	for _, c := range cases {
		if got := codecsPlayable([]byte(c.json)); got != c.want {
			t.Fatalf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
