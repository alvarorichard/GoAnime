package plutotv

import (
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVODSeekCache(t *testing.T) {
	var requests int
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/movie", http.StatusFound)
		case "/bad":
			http.Error(w, "missing", 404)
		case "/partial":
			w.Header().Set("Content-Range", "bytes 1-2/6")
			w.WriteHeader(206)
			_, _ = io.WriteString(w, "bc")
		default:
			_, _ = io.WriteString(w, "abcdef")
		}
	}))
	defer origin.Close()
	s := newPlaylistServer()
	request := func(path, method, span string, key bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/"+path, http.NoBody)
		r.Header.Set("Range", span)
		w := httptest.NewRecorder()
		s.serveVOD(w, r, vodObject{origin.URL + "/" + path, key})
		return w
	}
	require.Equal(t, "abcdef", request("movie", "GET", "bytes=0-", false).Body.String())
	require.Equal(t, "bc", request("movie", "GET", "bytes=1-2", false).Body.String())
	require.Equal(t, 1, requests)
	require.Equal(t, 200, request("key", "HEAD", "", true).Code)
	require.Equal(t, 307, request("redirect", "GET", "", false).Code)
	require.Equal(t, 307, request("bad", "GET", "", false).Code)
	require.Equal(t, 206, request("partial", "GET", "bytes=1-2", false).Code)
	require.Nil(t, s.vod.get("/partial"))
	var c vodCache
	c.put("1", []byte("12"), 3)
	c.put("2", []byte("3"), 3)
	require.NotNil(t, c.get("1"))
	c.put("3", []byte("4"), 3)
	require.Nil(t, c.get("2"))
	c.put("3", []byte("4"), 3)
}

func TestVODPlaylistIndexesOnlyPublishedAssets(t *testing.T) {
	p := &servedPlaylist{id: "film", text: "#EXTM3U\n#EXT-X-KEY:METHOD=AES-128,URI=\"https://cdn.pluto.tv/key\"\n#EXTINF:5,\nhttps://cdn.pluto.tv/file.ts?q=x\n#EXTINF:5,\nhttps://cdn.pluto.tv/file.ts?q=x\n#EXTINF:5,\nhttps://other.test/file.ts\n#EXT-X-ENDLIST\n"}
	p.indexVOD(Shared().trusted)
	require.Len(t, p.objects, 2)
	require.Equal(t, 2, strings.Count(p.text, "film/1.ts"))
	require.Contains(t, p.text, `URI="film/0.key"`)
	require.Contains(t, p.text, "https://other.test/file.ts")
}

func TestVODRegisteredRoutesAndUpstreamErrors(t *testing.T) {
	s := newPlaylistServer()
	local, err := s.publish("#EXTM3U\n#EXTINF:5,\nhttps://cdn.pluto.tv/a.ts\n#EXT-X-ENDLIST\n")
	require.NoError(t, err)
	id := strings.TrimSuffix(strings.TrimPrefix(local, s.base+"/plutotv/"), ".m3u8")
	s.vod.put("/plutotv/"+id+"/0.ts", []byte("video"), vodCacheBytes)
	status, _, body := fetchLocal(t, http.MethodGet, strings.TrimSuffix(local, ".m3u8")+"/0.ts")
	require.Equal(t, 200, status)
	require.Equal(t, "video", body)
	r := httptest.NewRequest("GET", "/segment", http.NoBody)
	for _, u := range []string{"https://%", "invalid-scheme://cdn.pluto.tv"} {
		require.Error(t, s.copyVOD(r.Context(), httptest.NewRecorder(), r, vodObject{url: u}))
	}
}
