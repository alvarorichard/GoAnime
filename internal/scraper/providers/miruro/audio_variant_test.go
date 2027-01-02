package miruro

import "testing"

func TestSelectVariantKeepsAPlaylistWithSeparateAudio(t *testing.T) {
	t.Parallel()
	playlist := []byte(`#EXTM3U
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="aac",NAME="English",LANGUAGE="en",URI="audio/en/index.m3u8"
#EXT-X-STREAM-INF:BANDWIDTH=2800000,RESOLUTION=1280x720,AUDIO="aac"
index-f2.m3u8
`)
	if got, ok := selectVariant(playlist, "https://cdn.example/master.m3u8", "720p"); ok {
		t.Errorf("picked the silent variant %q", got)
	}
}
