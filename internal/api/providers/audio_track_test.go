package providers

import "testing"

func TestStreamFromMetadataKeepsTheAudioTrack(t *testing.T) {
	t.Parallel()
	got := streamFromMetadata("https://cdn.example/master.m3u8", map[string]string{"audio_track": "en"})
	if got.AudioTrack != "en" || got.AudioLang != "" {
		t.Errorf("got track %q and language %q, want the track alone", got.AudioTrack, got.AudioLang)
	}
}
