package mediaextension

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCacheRangesFixedTTLAndRestart(t *testing.T) {
	data := bytes.Repeat([]byte("a"), int(BlockSize)+37)
	var calls atomic.Int32
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.ServeContent(w, r, "media", time.Time{}, bytes.NewReader(data))
	}))
	defer origin.Close()
	u, _ := url.Parse(origin.URL)
	dir := t.TempDir()
	c, e := New(dir, "secret", 32<<20, []string{u.Host})
	if e != nil {
		t.Fatal(e)
	}
	c.Client = origin.Client()
	now := time.Now()
	c.Now = func() time.Time { return now }
	f := Fetch{Key: "resource-version", Source: origin.URL, Size: int64(len(data)), Mime: "video/mp4", Range: fmt.Sprintf("bytes=%d-%d", BlockSize-3, BlockSize+5)}
	read := func(cache *Cache) []byte {
		raw, _ := json.Marshal(f)
		req := httptest.NewRequest("POST", "/fetch", bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer secret")
		w := httptest.NewRecorder()
		cache.ServeHTTP(w, req)
		if w.Code != 206 {
			t.Fatalf("status %d: %s", w.Code, w.Body.String())
		}
		if w.Header().Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", BlockSize-3, BlockSize+5, len(data)) {
			t.Fatal("range metadata")
		}
		return w.Body.Bytes()
	}
	if !bytes.Equal(read(c), data[BlockSize-3:BlockSize+6]) {
		t.Fatal("wrong bytes")
	}
	if calls.Load() != 2 {
		t.Fatal(calls.Load())
	}
	now = now.Add(3 * time.Hour)
	read(c)
	if calls.Load() != 2 {
		t.Fatal("warm cache missed")
	}
	restarted, _ := New(dir, "secret", 32<<20, []string{u.Host})
	restarted.Client = origin.Client()
	restarted.Now = c.Now
	read(restarted)
	if calls.Load() != 2 {
		t.Fatal("restart discarded valid cache")
	}
	now = now.Add(time.Hour + time.Second)
	read(restarted)
	if calls.Load() != 4 {
		t.Fatal("reads extended fixed TTL")
	}
}

func TestCacheRejectsUnauthorizedAndArbitraryOrigins(t *testing.T) {
	c, _ := New(t.TempDir(), "secret", 16<<20, []string{"allowed.example"})
	for _, tc := range []struct {
		token, source string
		status        int
	}{{"bad", "https://allowed.example/x", 401}, {"secret", "https://evil.example/x", 400}, {"secret", "http://allowed.example/x", 400}} {
		b, _ := json.Marshal(Fetch{Key: "x", Source: tc.source, Size: 2})
		r := httptest.NewRequest("POST", "/fetch", bytes.NewReader(b))
		r.Header.Set("Authorization", "Bearer "+tc.token)
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("%d != %d", w.Code, tc.status)
		}
	}
}

func TestOriginFailureDoesNotProduceSuccessfulResponse(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "denied", 403) }))
	defer s.Close()
	u, _ := url.Parse(s.URL)
	c, _ := New(t.TempDir(), "secret", 16<<20, []string{u.Host})
	c.Client = s.Client()
	b, _ := json.Marshal(Fetch{Key: "x", Source: s.URL, Size: 2})
	r := httptest.NewRequest("POST", "/fetch", bytes.NewReader(b))
	r.Header.Set("Authorization", "Bearer secret")
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	if w.Code != 502 {
		t.Fatal(w.Code)
	}
	raw, _ := io.ReadAll(w.Result().Body)
	if strings.Contains(string(raw), s.URL) {
		t.Fatal("origin leaked")
	}
}

func TestRangesAndPolicyValidation(t *testing.T) {
	for _, v := range []string{"bytes=10-", "bytes=9-3", "bytes=0-1,3-4", "other=0-1", "bytes=-0"} {
		if _, _, e := ByteRange(v, 10); e == nil {
			t.Fatal(v)
		}
	}
	a, b, e := ByteRange("bytes=-3", 10)
	if e != nil || a != 7 || b != 9 {
		t.Fatal(a, b, e)
	}
	p := Normalize(Policy{})
	if e := Validate(p); e != nil {
		t.Fatal(e)
	}
	p.ProbeTimeoutMs = p.LatencyThresholdMs
	if Validate(p) == nil {
		t.Fatal("invalid timeout accepted")
	}
}

func TestHeadDoesNotDownloadAndInvalidationStopsRefills(t *testing.T) {
	var calls atomic.Int32
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.ServeContent(w, r, "x", time.Time{}, bytes.NewReader([]byte("media")))
	}))
	defer origin.Close()
	u, _ := url.Parse(origin.URL)
	c, _ := New(t.TempDir(), "secret", 16<<20, []string{u.Host})
	c.Client = origin.Client()
	f := Fetch{ResourceID: "r1", Key: "r1-version", Source: origin.URL, Size: 5, Mime: "video/mp4", HeadOnly: true}
	request := func(path string, body any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", path, bytes.NewReader(b))
		r.Header.Set("Authorization", "Bearer secret")
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		return w
	}
	w := request("/fetch", f)
	if w.Code != 200 || calls.Load() != 0 || w.Body.Len() != 0 || w.Header().Get("Content-Length") != "5" {
		t.Fatal("HEAD downloaded body")
	}
	f.HeadOnly = false
	if request("/fetch", f).Body.String() != "media" || calls.Load() != 1 {
		t.Fatal("fill failed")
	}
	if request("/invalidate", map[string]string{"resourceId": "r1"}).Code != 204 {
		t.Fatal("invalidate failed")
	}
	if request("/fetch", f).Code != 502 || calls.Load() != 1 {
		t.Fatal("deleted media refilled")
	}
}
