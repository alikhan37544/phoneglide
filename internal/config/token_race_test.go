package config

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestLoadConcurrentTokenCreation(t *testing.T) {
	for round := 0; round < 4; round++ {
		dir := filepath.Join(t.TempDir(), "config")
		t.Setenv("PHONEGLIDE_CONFIG_DIR", dir)
		t.Setenv("PHONEGLIDE_TOKEN", "")

		const workers = 16
		start := make(chan struct{})
		type result struct {
			token string
			err   error
		}
		results := make(chan result, workers)
		var wg sync.WaitGroup
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				cfg, err := Load()
				if err != nil {
					results <- result{err: err}
					return
				}
				results <- result{token: cfg.Token}
			}()
		}
		close(start)
		wg.Wait()
		close(results)

		var want string
		var errs []error
		for res := range results {
			if res.err != nil {
				errs = append(errs, res.err)
				continue
			}
			if want == "" {
				want = res.token
			} else if res.token != want {
				t.Errorf("round %d: token mismatch: got %q, want %q", round, res.token, want)
			}
		}
		if len(errs) > 0 {
			t.Fatalf("round %d: concurrent Load errors: %v", round, errs)
		}
		if len(want) != 64 {
			t.Fatalf("round %d: token length = %d, want 64 hex chars", round, len(want))
		}
		data, err := os.ReadFile(filepath.Join(dir, "token"))
		if err != nil {
			t.Fatalf("round %d: read token file: %v", round, err)
		}
		if strings.TrimSpace(string(data)) != want {
			t.Fatalf("round %d: token file = %q, want %q", round, strings.TrimSpace(string(data)), want)
		}
	}
}

func TestCorruptTokenFailsClosed(t *testing.T) {
	cases := map[string]string{
		"short":      "short-token\n",
		"empty":      "",
		"whitespace": "   \n\t\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "config")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			tokenPath := filepath.Join(dir, "token")
			if err := os.WriteFile(tokenPath, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PHONEGLIDE_CONFIG_DIR", dir)
			t.Setenv("PHONEGLIDE_TOKEN", "")

			cfg, err := Load()
			if err == nil {
				t.Fatalf("Load accepted corrupt token file: %+v", cfg)
			}
			if !strings.Contains(strings.ToLower(err.Error()), "corrupt") && !strings.Contains(strings.ToLower(err.Error()), "truncated") {
				t.Fatalf("corrupt token error = %v, want corrupt/truncated wording", err)
			}
			after, readErr := os.ReadFile(tokenPath)
			if readErr != nil {
				t.Fatalf("read token after failed Load: %v", readErr)
			}
			if string(after) != content {
				t.Fatalf("corrupt token file was rewritten: got %q, want %q", string(after), content)
			}
		})
	}
}

func TestTokenEnvironmentValidation(t *testing.T) {
	t.Setenv("PHONEGLIDE_CONFIG_DIR", t.TempDir())
	t.Setenv("PHONEGLIDE_TOKEN", "too-short")
	if _, err := Load(); err == nil {
		t.Fatal("Load accepted a short PHONEGLIDE_TOKEN")
	}
	t.Setenv("PHONEGLIDE_TOKEN", "1234567890123456")
	cfg, err := Load()
	if err != nil || cfg.Token != "1234567890123456" {
		t.Fatalf("Load with 16-char token = %+v, %v", cfg, err)
	}
}

func TestLoadTrimsTokenFileNewline(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "config")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("a", 64)
	if err := os.WriteFile(filepath.Join(dir, "token"), []byte(token+"\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PHONEGLIDE_CONFIG_DIR", dir)
	t.Setenv("PHONEGLIDE_TOKEN", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Token != token {
		t.Fatalf("token = %q, want %q", cfg.Token, token)
	}
}
