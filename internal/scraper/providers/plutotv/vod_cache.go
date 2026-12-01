package plutotv

import (
	"bytes"
	"container/list"
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alvarorichard/Goanime/v2/internal/scraper/netx"
)

// Each registered VOD has immutable segment URLs. Keep recently read segments
// across seeks, with one memory budget for the entire loopback server.
const vodCacheBytes = 64 << 20
const maxCachedObject = 4 << 20

type vodObject struct {
	url string
	key bool
}

func (e *servedPlaylist) indexVOD(trusted func(string) bool) {
	if !strings.Contains(e.text, "#EXT-X-ENDLIST") || !strings.Contains(e.text, "#EXTINF:") {
		return
	}
	lines := strings.Split(e.text, "\n")
	names := make(map[string]string)
	local := func(raw, ext string) string {
		if name, ok := names[raw]; ok {
			return name
		}
		if !trusted(raw) {
			return raw
		}
		name := strconv.Itoa(len(e.objects)) + ext
		if e.objects == nil {
			e.objects = make(map[string]vodObject)
		}
		e.objects[name] = vodObject{url: raw, key: ext == ".key"}
		names[raw] = e.id + "/" + name
		return names[raw]
	}
	for i, line := range lines {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "#EXT-X-KEY:METHOD=AES-128,"):
			if m := keyURIRe.FindStringSubmatchIndex(line); len(m) == 4 {
				lines[i] = line[:m[2]] + local(line[m[2]:m[3]], ".key") + line[m[3]:]
			}
		case strings.HasPrefix(line, "https://"):
			path, _, _ := strings.Cut(line, "?")
			if strings.HasSuffix(path, ".ts") {
				lines[i] = local(line, ".ts")
			}
		}
	}
	e.text = strings.Join(lines, "\n")
}

type cachedObject struct {
	id   string
	data []byte
}

type vodCache struct {
	mu     sync.Mutex
	items  map[string]*list.Element
	recent list.List
	bytes  int
}

func (c *vodCache) get(id string) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el := c.items[id]; el != nil {
		c.recent.MoveToFront(el)
		return el.Value.(cachedObject).data
	}
	return nil
}

func (c *vodCache) put(id string, data []byte, budget int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(data) == 0 || len(data) > budget || c.items[id] != nil {
		return
	}
	if c.items == nil {
		c.items = make(map[string]*list.Element)
	}
	c.items[id] = c.recent.PushFront(cachedObject{id, data})
	c.bytes += len(data)
	for c.bytes > budget || c.recent.Len() > 512 {
		el := c.recent.Back()
		old := el.Value.(cachedObject)
		c.recent.Remove(el)
		delete(c.items, old.id)
		c.bytes -= len(old.data)
	}
}

// Media uses net/http's pooled connections; the catalog client's short
// timeout is unsuitable for a large segment on a slow connection.
var vodHTTPClient = &http.Client{
	Timeout:       45 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (s *playlistServer) serveVOD(w http.ResponseWriter, r *http.Request, obj vodObject) {
	id := r.URL.Path
	if obj.key {
		w.Header().Set("Content-Type", "application/octet-stream")
	} else {
		w.Header().Set("Content-Type", "video/mp2t")
	}
	if data := s.vod.get(id); data != nil {
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
		return
	}
	if err := s.copyVOD(r.Context(), w, r, obj); err != nil && r.Context().Err() == nil {
		// A CDN may serve a different representation or redirect this client.
		// Let the player use the original URL as it did with a direct playlist.
		http.Redirect(w, r, obj.url, http.StatusTemporaryRedirect)
	}
}

func (s *playlistServer) copyVOD(ctx context.Context, w http.ResponseWriter, r *http.Request, obj vodObject) error {
	req, err := http.NewRequestWithContext(ctx, r.Method, obj.url, http.NoBody)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", netx.UserAgent)
	if requestRange := r.Header.Get("Range"); requestRange != "" && requestRange != "bytes=0-" {
		req.Header.Set("Range", requestRange)
	}
	resp, err := s.mediaClient.Do(req) // #nosec G704 -- URLs are selected from registered Pluto CDN objects
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return errors.New(resp.Status)
	}
	for _, key := range []string{"Content-Length", "Content-Range", "Accept-Ranges"} {
		if value := resp.Header.Get(key); value != "" {
			w.Header().Set(key, value)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method == http.MethodHead {
		return nil
	}
	// Deliver the first bytes immediately. Admit only complete, size-bounded
	// responses so abandoning a seek cannot leave a truncated cache entry.
	if resp.StatusCode == http.StatusOK && resp.ContentLength > 0 && resp.ContentLength <= maxCachedObject {
		var saved bytes.Buffer
		saved.Grow(int(resp.ContentLength))
		n, copyErr := io.CopyN(io.MultiWriter(w, &saved), resp.Body, resp.ContentLength)
		if copyErr == nil && n == resp.ContentLength {
			s.vod.put(r.URL.Path, saved.Bytes(), vodCacheBytes)
		}
	} else {
		_, _ = io.Copy(w, resp.Body)
	}
	return nil
}
