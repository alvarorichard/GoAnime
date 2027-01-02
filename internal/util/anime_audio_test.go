package util

import "testing"

// Not parallel: it rewrites the flag globals.
func TestRequestedAnimeAudio(t *testing.T) {
	lang, explicit := GlobalAudioLanguage, GlobalAudioLanguageExplicit
	t.Cleanup(func() { GlobalAudioLanguage, GlobalAudioLanguageExplicit = lang, explicit })

	for _, tc := range []struct {
		audio    string
		explicit bool
		want     string
	}{
		{"english", true, "dub"},
		{" ENG ", true, "dub"},
		{"japanese", true, "sub"},
		{"japanese,english", true, "sub"},
		{"pt-BR,english", true, "dub"},
		{"pt-BR", true, ""},
		{"pt-BR,pt,english", false, ""}, // the flag's default is not a choice
	} {
		GlobalAudioLanguage, GlobalAudioLanguageExplicit = tc.audio, tc.explicit
		if got := RequestedAnimeAudio(); got != tc.want {
			t.Errorf("--audio %q (explicit %v): got %q, want %q", tc.audio, tc.explicit, got, tc.want)
		}
	}
}
