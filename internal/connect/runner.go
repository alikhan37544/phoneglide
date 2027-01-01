package connect

import (
	"context"
	"os/exec"
	"sync"
	"time"

	"github.com/alikhan37544/phoneglide/internal/winproc"
)

// maxOutputBytes caps command output captured by ExecRunner (1 MiB).
const maxOutputBytes = 1 << 20

// Runner executes an external command and returns its combined output.
// Implementations must respect ctx cancellation.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

// ExecRunner runs commands using os/exec. It captures combined stdout and
// stderr, caps the captured output at roughly 1 MiB, and cancels the process
// when ctx is done.
type ExecRunner struct{}

type cappedBuffer struct {
	mu    sync.Mutex
	buf   []byte
	limit int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(p) > 0 && len(b.buf) < b.limit {
		n := b.limit - len(b.buf)
		if n > len(p) {
			n = len(p)
		}
		b.buf = append(b.buf, p[:n]...)
	}
	// Always report the full write so the copying goroutine drains the pipe.
	return len(p), nil
}

func (b *cappedBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]byte, len(b.buf))
	copy(out, b.buf)
	return out
}

// Run executes name with args, returning combined stdout/stderr. If ctx is
// canceled or its deadline expires, Run returns ctx.Err() (and any output
// captured so far).
func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cmd := exec.CommandContext(ctx, name, args...)
	winproc.Configure(cmd, false)
	buf := &cappedBuffer{limit: maxOutputBytes}
	cmd.Stdout = buf
	cmd.Stderr = buf
	// Avoid waiting forever for inherited pipes if a descendant survives the
	// killed process.
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	out := buf.Bytes()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return out, ctxErr
	}
	return out, err
}
