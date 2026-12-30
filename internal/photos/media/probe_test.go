package media

import "testing"

func TestParseDimsRotationAndPlayable(t *testing.T) {
	raw := []byte(`{"streams":[
		{"codec_type":"video","codec_name":"hevc","width":1920,"height":1080,"side_data_list":[{"rotation":-90}]},
		{"codec_type":"audio","codec_name":"aac"}
	]}`)
	p, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	w, h, ok := p.Dims()
	if !ok || w != 1080 || h != 1920 {
		t.Fatalf("dims = %dx%d ok=%v, want 1080x1920", w, h, ok)
	}
	if p.Playable() {
		t.Fatal("hevc should not be playable in browsers")
	}
	q, _ := Parse([]byte(`{"streams":[{"codec_type":"video","codec_name":"h264","width":640,"height":480},{"codec_type":"audio","codec_name":"aac"}]}`))
	if !q.Playable() {
		t.Fatal("h264+aac should be playable")
	}
}
