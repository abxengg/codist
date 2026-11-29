package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	cloud "github.com/abxengg/codist-cloud"
	"github.com/abxengg/codist/internal/config"
)

// A repository with a cloud service turned on sends every model call there, with the person's key, counts what it
// costs in the data folder, and reports the model not ready once the day's limit is reached.
func TestCloudModel(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("%s %s without the key", r.Method, r.URL.Path)
		}
		switch r.URL.Path {
		case "/v1/models":
			io.WriteString(w, `{"data":[{"id":"cloud-model"}]}`)
		case "/v1/chat/completions":
			calls.Add(1)
			io.WriteString(w, `{"choices":[{"message":{"content":"{\"ok\":true}"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1000,"completion_tokens":100}}`)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	t.Setenv("CODIST_MODEL_KEY", "test-key")
	t.Setenv("CODIST_CLOUD_PRICE", "2,10")        // $0.003 a call
	t.Setenv("CODIST_CLOUD_DAILY_LIMIT", "0.005") // the second call ends the day over it
	cfg := config.Defaults(t.TempDir())
	cfg.DataDir, cfg.Cloud, cfg.Model = t.TempDir(), srv.URL+"/v1", "cloud-model"

	c, err := NewModel(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if c.Remote == nil || c.Name != "cloud-model" {
		t.Fatalf("not the cloud model: %+v", c)
	}
	ctx := context.Background()
	if ok, note := c.Status(ctx); !ok {
		t.Fatalf("status %q", note)
	}
	var out struct{ OK bool }
	for range 2 {
		if _, err := c.ChatJSON(ctx, "system", "user", nil, &out); err != nil || !out.OK {
			t.Fatalf("%v %+v", err, out)
		}
	}
	ok, note := c.Status(ctx)
	if ok || !strings.Contains(note, "reached its limit") || calls.Load() != 2 {
		t.Errorf("over the limit: %v %q, %d calls", ok, note, calls.Load())
	}
	spend, _ := cloud.NewSpend(cfg.DataDir + "/cloud-spend")
	if d, err := spend.Day(time.Now()); err != nil || d.Calls != 2 || d.Models["cloud-model"] != 2 {
		t.Errorf("spending %+v %v", d, err)
	}

	// No cloud: the person's own model server, as before.
	cfg.Cloud = ""
	if c, err := NewModel(cfg); err != nil || c.Remote != nil || c.URL != "http://localhost:11434" {
		t.Errorf("local: %+v %v", c, err)
	}
	// A service Codist does not know, and a known one without a key, say how to go on.
	cfg.Cloud = "skynet"
	if _, err := NewModel(cfg); err == nil || !strings.Contains(err.Error(), "CODIST_CLOUD=off") {
		t.Errorf("unknown service: %v", err)
	}
	t.Setenv("CODIST_MODEL_KEY", "")
	t.Setenv("GEMINI_API_KEY", "")
	cfg.Cloud, cfg.Model = "gemini", "gemini-3-flash-preview"
	if _, err := NewModel(cfg); err == nil || !strings.Contains(err.Error(), "GEMINI_API_KEY") || !strings.Contains(err.Error(), "CODIST_CLOUD=off") {
		t.Errorf("no key: %v", err)
	}
}
