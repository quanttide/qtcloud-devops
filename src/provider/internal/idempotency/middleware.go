package idempotency

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/httpx"
	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/repo"
	"github.com/quanttide/quanttide-core-toolkit/packages/go/pkg/storage"
)

const (
	// maxKeyLen 是幂等键的最大长度（trim 后）。
	maxKeyLen = 255
	// maxBodyBytes 是参与幂等指纹计算与重放记录的请求体上限；超过时不启用幂等，原样交给下游。
	maxBodyBytes = 1 << 20
)

// Middleware 是幂等键中间件：写方法带 Idempotency-Key 时按 (键) 去重与重放。
//
// 语义：
//   - 幂等键按全局维度使用（不按路径隔离）：同键不同方法 / 路径 / 请求体返回 409 conflict；
//   - 首次请求执行处理函数并记录状态码、Content-Type 与响应体；去重窗口内的重复请求重放该响应，
//     并带 `Idempotent-Replayed: true` 响应头，不再次执行处理函数；
//   - 5xx 响应不缓存（删除占位记录），客户端重试时重新执行；
//   - 同一实例内同键请求串行处理；跨实例为尽力而为（占位记录在存储层，极端并发下可能各执行一次）；
//   - 读方法（GET / HEAD / OPTIONS）与未带幂等键的请求不参与。
type Middleware struct {
	records *repo.Collection[Record]
	ttl     time.Duration
	now     func() time.Time
	locks   *keyedMutex
}

// New 构造幂等中间件；ttl 为去重窗口（<=0 时不做幂等，直接放行）。
func New(st storage.Storage, ttl time.Duration) *Middleware {
	return &Middleware{
		records: repo.NewCollection[Record](st, Collection),
		ttl:     ttl,
		now:     func() time.Time { return time.Now().UTC() },
		locks:   newKeyedMutex(),
	}
}

// Wrap 返回包上幂等处理的下游处理器，可直接传给 server.App.Use。
func (m *Middleware) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m.ttl <= 0 || isSafeMethod(r.Method) {
			next.ServeHTTP(w, r)
			return
		}
		key := strings.TrimSpace(r.Header.Get(Header))
		if key == "" {
			next.ServeHTTP(w, r)
			return
		}
		if len(key) > maxKeyLen {
			writeError(w, http.StatusBadRequest, "invalid_request",
				fmt.Sprintf("幂等键 Idempotency-Key 长度不能超过 %d", maxKeyLen))
			return
		}

		body := []byte(nil)
		if r.Body != nil {
			buf, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_request", "读取请求体失败")
				return
			}
			if len(buf) > maxBodyBytes {
				// 超出幂等记录上限：还原请求体后直接交给下游，不参与去重。
				r.Body = restoredBody{Reader: io.MultiReader(bytes.NewReader(buf), r.Body), Closer: r.Body}
				next.ServeHTTP(w, r)
				return
			}
			body = buf
			r.Body = io.NopCloser(bytes.NewReader(body))
		}

		hash := requestHash(r.Method, r.URL.Path, body)
		id := keyID(key)
		unlock := m.locks.lock(id)
		defer unlock()

		now := m.now()
		rec, err := m.records.Get(id)
		if err != nil && !errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusInternalServerError, "internal_error", "幂等记录读取失败")
			return
		}
		if err == nil && now.Before(rec.ExpiresAt) {
			if rec.Method != r.Method || rec.Path != r.URL.Path || rec.RequestHash != hash {
				writeError(w, http.StatusConflict, "conflict",
					"幂等键已用于其他请求：请换用新的 Idempotency-Key，或使用相同的方法、路径与请求体")
				return
			}
			if rec.State != StateCompleted {
				writeError(w, http.StatusConflict, "conflict", "同一幂等键的请求正在处理中，请稍后重试")
				return
			}
			replay(w, rec)
			return
		}

		pending := Record{
			Key:         key,
			Method:      r.Method,
			Path:        r.URL.Path,
			RequestHash: hash,
			State:       StatePending,
			CreatedAt:   now,
			UpdatedAt:   now,
			ExpiresAt:   now.Add(m.ttl),
		}
		if err := m.records.Put(id, &pending); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "幂等记录写入失败")
			return
		}

		cap := &responseCapture{header: make(http.Header)}
		next.ServeHTTP(cap, r)
		status := cap.statusCode()
		if status >= http.StatusInternalServerError {
			// 5xx 不缓存：删掉占位记录，客户端重试时重新执行。
			_ = m.records.Delete(id)
			writeCaptured(w, cap, status)
			return
		}
		done := pending
		done.State = StateCompleted
		done.Status = status
		done.ContentType = cap.header.Get("Content-Type")
		done.Body = cap.body.String()
		done.UpdatedAt = m.now()
		// 记录写入失败只影响后续重放，不改变本次响应。
		_ = m.records.Put(id, &done)
		writeCaptured(w, cap, status)
	})
}

// requestHash 计算 (方法, 路径, 请求体) 的指纹，用于识别同键不同请求的误用。
func requestHash(method, path string, body []byte) string {
	h := sha256.New()
	_, _ = io.WriteString(h, method)
	_, _ = h.Write([]byte{'\n'})
	_, _ = io.WriteString(h, path)
	_, _ = h.Write([]byte{'\n'})
	_, _ = h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

// keyID 把幂等键映射为记录 ID（幂等键原文不落文件名）。
func keyID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// replay 重放首次请求的响应。
func replay(w http.ResponseWriter, rec *Record) {
	if rec.ContentType != "" {
		w.Header().Set("Content-Type", rec.ContentType)
	}
	w.Header().Set(ReplayHeader, "true")
	status := rec.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	if status == http.StatusNoContent || status == http.StatusNotModified {
		return
	}
	_, _ = io.WriteString(w, rec.Body)
}

// responseCapture 缓存下游 handler 的状态码、响应头与响应体。
type responseCapture struct {
	header http.Header
	body   bytes.Buffer
	status int
}

func (c *responseCapture) Header() http.Header { return c.header }

func (c *responseCapture) WriteHeader(code int) {
	if c.status == 0 {
		c.status = code
	}
}

func (c *responseCapture) Write(p []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	return c.body.Write(p)
}

func (c *responseCapture) statusCode() int {
	if c.status == 0 {
		return http.StatusOK
	}
	return c.status
}

// writeCaptured 把缓存的响应原样写回真实响应。
func writeCaptured(w http.ResponseWriter, cap *responseCapture, status int) {
	for k, vs := range cap.header {
		w.Header().Del(k)
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(status)
	if status == http.StatusNoContent || status == http.StatusNotModified {
		return
	}
	_, _ = w.Write(cap.body.Bytes())
}

func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	return false
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	httpx.WriteError(w, httpx.Nested, status, code, message)
}

// restoredBody 让「已读出一部分 + 剩余原流」拼回请求体。
type restoredBody struct {
	io.Reader
	io.Closer
}

// keyedMutex 是按 key 串行化的互斥锁表；最后一个持有者释放后回收条目。
type keyedMutex struct {
	mu sync.Mutex
	m  map[string]*lockEntry
}

type lockEntry struct {
	mu   sync.Mutex
	refs int
}

func newKeyedMutex() *keyedMutex {
	return &keyedMutex{m: make(map[string]*lockEntry)}
}

func (k *keyedMutex) lock(key string) func() {
	k.mu.Lock()
	e := k.m[key]
	if e == nil {
		e = &lockEntry{}
		k.m[key] = e
	}
	e.refs++
	k.mu.Unlock()

	e.mu.Lock()
	return func() {
		e.mu.Unlock()
		k.mu.Lock()
		e.refs--
		if e.refs == 0 {
			delete(k.m, key)
		}
		k.mu.Unlock()
	}
}
