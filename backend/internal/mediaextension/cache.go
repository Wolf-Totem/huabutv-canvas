// Package mediaextension implements the independent, bounded media byte cache.
package mediaextension

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const BlockSize int64 = 4 << 20
const CacheTTL = 4 * time.Hour

type Fetch struct {
	ResourceID string `json:"resourceId"`
	HeadOnly   bool   `json:"headOnly"`
	Key        string `json:"key"`
	Source     string `json:"source"`
	Size       int64  `json:"size"`
	ETag       string `json:"etag"`
	Mime       string `json:"mime"`
	Range      string `json:"range"`
}

type inflightBlock struct {
	done chan struct{}
	data []byte
	err  error
}

type Cache struct {
	Dir, Token string
	MaxBytes   int64
	Hosts      []string
	Client     *http.Client
	Now        func() time.Time
	mu         sync.Mutex
	inflightMu sync.Mutex
	inflight   map[string]*inflightBlock
	slots      chan struct{}
}

func New(dir, token string, maxBytes int64, hosts []string) (*Cache, error) {
	if token == "" || maxBytes < BlockSize {
		return nil, fmt.Errorf("cache token and capacity required")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &Cache{Dir: dir, Token: token, MaxBytes: maxBytes, Hosts: hosts, Now: time.Now,
		Client: &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, slots: make(chan struct{}, 8)}, nil
}

func (c *Cache) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/health" {
		w.WriteHeader(200)
		return
	}
	if (r.URL.Path != "/fetch" && r.URL.Path != "/invalidate") || r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+c.Token)) != 1 {
		http.Error(w, "unauthorized", 401)
		return
	}
	if r.URL.Path == "/invalidate" {
		var input struct {
			ResourceID string `json:"resourceId"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil || input.ResourceID == "" || len(input.ResourceID) > 200 {
			http.Error(w, "invalid resource", 400)
			return
		}
		if err := c.invalidate(input.ResourceID); err != nil {
			http.Error(w, "cache invalidation failed", 500)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var f Fetch
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&f); err != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	u, err := url.Parse(f.Source)
	allowed := false
	if err == nil {
		for _, host := range c.Hosts {
			if strings.EqualFold(u.Host, strings.TrimSpace(host)) {
				allowed = true
			}
		}
	}
	if !allowed || u.Scheme != "https" || u.User != nil || f.Key == "" || f.Size < 0 || f.Size > 20<<30 {
		http.Error(w, "invalid origin", 400)
		return
	}
	start, end, err := ByteRange(f.Range, f.Size)
	if err != nil {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", f.Size))
		http.Error(w, "invalid range", 416)
		return
	}
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-r.Context().Done():
		return
	}
	w.Header().Set("Content-Type", f.Mime)
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if f.ETag != "" {
		w.Header().Set("ETag", f.ETag)
	}
	if f.Size == 0 {
		w.Header().Set("Content-Length", "0")
		w.WriteHeader(200)
		return
	}
	if f.HeadOnly {
		w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
		if f.Range != "" {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, f.Size))
			w.WriteHeader(206)
		} else {
			w.WriteHeader(200)
		}
		return
	}
	// Fetch the first block before committing headers so origin failures are real errors.
	first, err := c.block(r, f, start/BlockSize)
	if err != nil {
		http.Error(w, "media origin unavailable", 502)
		return
	}
	w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
	if f.Range != "" {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, f.Size))
		w.WriteHeader(206)
	} else {
		w.WriteHeader(200)
	}
	for offset := start; offset <= end; {
		index := offset / BlockSize
		data := first
		if index != start/BlockSize {
			data, err = c.block(r, f, index)
			if err != nil {
				panic(http.ErrAbortHandler)
			}
		}
		lo := offset - index*BlockSize
		hi := int64(len(data))
		if remaining := end - offset + 1; hi-lo > remaining {
			hi = lo + remaining
		}
		if lo < 0 || hi <= lo || hi > int64(len(data)) {
			panic(http.ErrAbortHandler)
		}
		if _, err = w.Write(data[lo:hi]); err != nil {
			return
		}
		if flush, ok := w.(http.Flusher); ok {
			flush.Flush()
		}
		offset += hi - lo
	}
}

func ByteRange(value string, size int64) (int64, int64, error) {
	if value == "" {
		return 0, size - 1, nil
	}
	if !strings.HasPrefix(value, "bytes=") || strings.Contains(value, ",") || size == 0 {
		return 0, 0, fmt.Errorf("invalid range")
	}
	parts := strings.Split(strings.TrimPrefix(value, "bytes="), "-")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid range")
	}
	if parts[0] == "" {
		n, e := strconv.ParseInt(parts[1], 10, 64)
		if e != nil || n <= 0 {
			return 0, 0, fmt.Errorf("invalid suffix")
		}
		if n > size {
			n = size
		}
		return size - n, size - 1, nil
	}
	start, e := strconv.ParseInt(parts[0], 10, 64)
	if e != nil || start < 0 || start >= size {
		return 0, 0, fmt.Errorf("invalid start")
	}
	end := size - 1
	if parts[1] != "" {
		end, e = strconv.ParseInt(parts[1], 10, 64)
		if e != nil || end < start {
			return 0, 0, fmt.Errorf("invalid end")
		}
		if end >= size {
			end = size - 1
		}
	}
	return start, end, nil
}

func (c *Cache) block(r *http.Request, f Fetch, index int64) ([]byte, error) {
	owner := cacheOwner(f.ResourceID)
	h := sha256.Sum256([]byte(f.Key + "\n" + strconv.FormatInt(f.Size, 10) + "\n" + f.ETag))
	dir := filepath.Join(c.Dir, hex.EncodeToString(h[:]))
	expiresPath := filepath.Join(dir, "expires")
	name := filepath.Join(dir, strconv.FormatInt(index, 10)+".bin")
	start := index * BlockSize
	end := start + BlockSize - 1
	if end >= f.Size {
		end = f.Size - 1
	}
	length := end - start + 1

	// 1. 短锁检查删除标记、过期状态与本地缓存命中；绝不持锁发起回源网络下载。
	c.mu.Lock()
	if f.ResourceID != "" {
		stamp, _ := os.ReadFile(filepath.Join(c.Dir, ".deleted", owner))
		until, _ := strconv.ParseInt(string(stamp), 10, 64)
		if until > c.Now().Unix() {
			c.mu.Unlock()
			return nil, fmt.Errorf("resource deleted")
		}
	}
	stamp, _ := os.ReadFile(expiresPath)
	expires, _ := strconv.ParseInt(string(stamp), 10, 64)
	if expires <= c.Now().Unix() {
		if err := os.RemoveAll(dir); err != nil {
			c.mu.Unlock()
			return nil, err
		}
		expires = 0
	}
	if data, err := os.ReadFile(name); err == nil && int64(len(data)) == length {
		c.mu.Unlock()
		return data, nil
	}
	c.mu.Unlock()

	// 2. 按分片键做同块并发合并（singleflight），不同分片完全并行回源。
	flightKey := dir + "/" + strconv.FormatInt(index, 10)
	c.inflightMu.Lock()
	if c.inflight == nil {
		c.inflight = make(map[string]*inflightBlock)
	}
	if existing, ok := c.inflight[flightKey]; ok {
		c.inflightMu.Unlock()
		select {
		case <-existing.done:
			return existing.data, existing.err
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
	}
	flight := &inflightBlock{done: make(chan struct{})}
	c.inflight[flightKey] = flight
	c.inflightMu.Unlock()

	var (
		data []byte
		err  error
	)
	defer func() {
		flight.data = data
		flight.err = err
		close(flight.done)
		c.inflightMu.Lock()
		delete(c.inflight, flightKey)
		c.inflightMu.Unlock()
	}()

	req, reqErr := http.NewRequestWithContext(r.Context(), http.MethodGet, f.Source, nil)
	if reqErr != nil {
		err = reqErr
		return nil, err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	if f.ETag != "" {
		req.Header.Set("If-Match", f.ETag)
	}
	resp, doErr := c.Client.Do(req)
	if doErr != nil {
		err = fmt.Errorf("origin request failed")
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 206 && !(resp.StatusCode == 200 && start == 0 && length == f.Size) {
		err = fmt.Errorf("origin status %d", resp.StatusCode)
		return nil, err
	}
	if resp.StatusCode == 206 && resp.Header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", start, end, f.Size) {
		err = fmt.Errorf("origin range mismatch")
		return nil, err
	}
	fetched, readErr := io.ReadAll(io.LimitReader(resp.Body, length+1))
	if readErr != nil || int64(len(fetched)) != length {
		err = fmt.Errorf("incomplete origin block")
		return nil, err
	}

	// 3. 短锁做空间淘汰与原子落盘，回源前已下载完成不阻塞其它并发分片。
	c.mu.Lock()
	defer c.mu.Unlock()
	if f.ResourceID != "" {
		stamp, _ := os.ReadFile(filepath.Join(c.Dir, ".deleted", owner))
		until, _ := strconv.ParseInt(string(stamp), 10, 64)
		if until > c.Now().Unix() {
			err = fmt.Errorf("resource deleted")
			return nil, err
		}
	}
	if err = c.makeRoom(length); err != nil {
		return nil, err
	}
	if _, statErr := os.Stat(expiresPath); os.IsNotExist(statErr) {
		expires = 0
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err = os.WriteFile(filepath.Join(dir, "owner"), []byte(owner), 0600); err != nil {
		return nil, err
	}
	if expires == 0 {
		expires = c.Now().Add(CacheTTL).Unix()
		if err = os.WriteFile(expiresPath, []byte(strconv.FormatInt(expires, 10)), 0600); err != nil {
			return nil, err
		}
	}
	tmp := name + ".part"
	if err = os.WriteFile(tmp, fetched, 0600); err != nil {
		return nil, err
	}
	if err = os.Rename(tmp, name); err != nil {
		os.Remove(tmp)
		return nil, err
	}
	data = fetched
	return data, nil
}

func (c *Cache) makeRoom(incoming int64) error {
	var total int64
	type entry struct {
		path    string
		expires int64
		bytes   int64
	}
	var entries []entry
	dirs, err := os.ReadDir(c.Dir)
	if err != nil {
		return err
	}
	for _, d := range dirs {
		if !d.IsDir() || len(d.Name()) != 64 {
			continue
		}
		p := filepath.Join(c.Dir, d.Name())
		raw, _ := os.ReadFile(filepath.Join(p, "expires"))
		exp, _ := strconv.ParseInt(string(raw), 10, 64)
		if exp <= c.Now().Unix() {
			if err = os.RemoveAll(p); err != nil {
				return err
			}
			continue
		}
		var n int64
		if err = filepath.WalkDir(p, func(_ string, d os.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if !d.IsDir() {
				i, e := d.Info()
				if e != nil {
					return e
				}
				n += i.Size()
			}
			return nil
		}); err != nil {
			return err
		}
		total += n
		entries = append(entries, entry{p, exp, n})
	}
	for total+incoming+128 > c.MaxBytes && len(entries) > 0 {
		oldest := 0
		for i := range entries {
			if entries[i].expires < entries[oldest].expires {
				oldest = i
			}
		}
		e := entries[oldest]
		if err = os.RemoveAll(e.path); err != nil {
			return err
		}
		total -= e.bytes
		entries = append(entries[:oldest], entries[oldest+1:]...)
	}
	if total+incoming+128 > c.MaxBytes {
		return fmt.Errorf("cache capacity exceeded")
	}
	return nil
}

func cacheOwner(id string) string { h := sha256.Sum256([]byte(id)); return hex.EncodeToString(h[:]) }

func (c *Cache) invalidate(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	owner := cacheOwner(id)
	deleted := filepath.Join(c.Dir, ".deleted")
	if err := os.MkdirAll(deleted, 0700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(deleted, owner), []byte(strconv.FormatInt(c.Now().Add(CacheTTL).Unix(), 10)), 0600); err != nil {
		return err
	}
	dirs, err := os.ReadDir(c.Dir)
	if err != nil {
		return err
	}
	for _, d := range dirs {
		if !d.IsDir() || len(d.Name()) != 64 {
			continue
		}
		p := filepath.Join(c.Dir, d.Name())
		raw, _ := os.ReadFile(filepath.Join(p, "owner"))
		if string(raw) == owner {
			if err = os.RemoveAll(p); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *Cache) Cleanup() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	deleted := filepath.Join(c.Dir, ".deleted")
	entries, _ := os.ReadDir(deleted)
	for _, d := range entries {
		if d.IsDir() {
			continue
		}
		p := filepath.Join(deleted, d.Name())
		raw, _ := os.ReadFile(p)
		expiry, _ := strconv.ParseInt(string(raw), 10, 64)
		if expiry <= c.Now().Unix() {
			if err := os.Remove(p); err != nil {
				return err
			}
		}
	}
	return c.makeRoom(0)
}
