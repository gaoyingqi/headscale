package hscontrol

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	zl "github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSecurityHeaders(t *testing.T) {
	handler := securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	handler.ServeHTTP(rec, req)

	h := rec.Result().Header
	assert.Equal(t, "DENY", h.Get("X-Frame-Options"))
	assert.Equal(t, "frame-ancestors 'none'", h.Get("Content-Security-Policy"))
	assert.Equal(t, "nosniff", h.Get("X-Content-Type-Options"))
	assert.Equal(t, "no-referrer", h.Get("Referrer-Policy"))
}

func TestACMELoggerKeepsErrorBodyReadable(t *testing.T) {
	const problem = `{"type":"urn:ietf:params:acme:error:badNonce","detail":"JWS has an invalid anti-replay nonce","status":400}`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(problem))
	}))
	defer server.Close()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)

	resp, err := (&acmeLogger{rt: http.DefaultTransport}).RoundTrip(req)
	require.NoError(t, err)

	defer resp.Body.Close()

	// acme parses the body to classify errors such as badNonce, so it has to
	// survive the logging middleware.
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.JSONEq(t, problem, string(body))
}

// TestPureStreamSanitizeRequestID 覆盖入站 X-Request-ID 的清洗与截断：
// 移除控制字符、截断到 128 个字符、空值保持为空。
func TestPureStreamSanitizeRequestID(t *testing.T) {
	long := strings.Repeat("a", 127) + "B" + strings.Repeat("c", 50)

	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "empty", raw: "", want: ""},
		{name: "plain", raw: "req-123", want: "req-123"},
		{name: "control characters removed", raw: "req\r\n-\x00\t123\x7f", want: "req-123"},
		{name: "unicode control removed", raw: "req-\u0085id", want: "req-id"},
		{name: "truncated to 128 chars", raw: long, want: strings.Repeat("a", 127) + "B"},
		{name: "only control characters", raw: "\r\n\t\x00", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, sanitizeRequestID(tt.raw))
		})
	}
}

// TestPureStreamAccessLogRequestID 验证访问日志只采纳入站 X-Request-ID：
// 不取 chi 自动生成的 context request id；Write 时有值输出 request_id、空值省略。
func TestPureStreamAccessLogRequestID(t *testing.T) {
	logger := &zerologRequestLogger{}

	t.Run("inbound header sanitized", func(t *testing.T) {
		req := httptest.NewRequestWithContext(
			context.Background(), http.MethodPost, "/api/v1/node/1/expire", nil,
		)
		req.Header.Set("X-Request-ID", "req-\r\n123\x00"+strings.Repeat("x", 200))

		entry, ok := logger.NewLogEntry(req).(*zerologLogEntry)
		require.True(t, ok)
		assert.Equal(t, "req-123"+strings.Repeat("x", 121), entry.requestID)
	})

	t.Run("chi generated request id is ignored", func(t *testing.T) {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/health", nil)
		// 模拟 chi middleware.RequestID 在请求头缺失时写入 context 的自动 ID。
		req = req.WithContext(context.WithValue(
			req.Context(), middleware.RequestIDKey, "host/generated-000001",
		))

		entry, ok := logger.NewLogEntry(req).(*zerologLogEntry)
		require.True(t, ok)
		assert.Empty(t, entry.requestID, "不得使用 chi 自动生成的 request id")
	})

	t.Run("write includes request_id when present and omits when empty", func(t *testing.T) {
		prev := zl.GlobalLevel()
		zl.SetGlobalLevel(zl.TraceLevel)
		t.Cleanup(func() { zl.SetGlobalLevel(prev) })

		var buf bytes.Buffer

		testLogger := zl.New(&buf)

		withID := &zerologLogEntry{
			method:    http.MethodPost,
			path:      "/api/v1/node/1/expire",
			proto:     "HTTP/1.1",
			remote:    "127.0.0.1:1234",
			requestID: "req-123",
		}
		writeAccessLog(&testLogger, withID, http.StatusOK, 42, 10*time.Millisecond)

		var record map[string]any
		require.NoError(t, json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &record))
		assert.Equal(t, "req-123", record["request_id"])
		assert.Equal(t, "http request", record["message"])

		buf.Reset()

		withoutID := &zerologLogEntry{
			method: http.MethodGet,
			path:   "/health",
			proto:  "HTTP/1.1",
			remote: "127.0.0.1:1234",
		}
		writeAccessLog(&testLogger, withoutID, http.StatusOK, 2, time.Millisecond)

		record = nil
		require.NoError(t, json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &record))
		_, hasRequestID := record["request_id"]
		assert.False(t, hasRequestID, "空 request_id 必须省略")
	})
}
