package ytdlpdl

import "testing"

func TestFormatNamesTheAudioTrack(t *testing.T) {
	t.Parallel()
	for track, want := range map[string]string{
		"":   "bestvideo+bestaudio/best",
		"en": "bestvideo+bestaudio[language^=en]/bestvideo+bestaudio/best",
	} {
		if got := format(track); got != want {
			t.Errorf("format(%q) = %q, want %q", track, got, want)
		}
	}
}
