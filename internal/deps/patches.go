package deps

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	// pymobiledevice3 11.85.x's Windows VNC server uses os.dup() on a socket
	// fileno, which fails on Windows (os.dup expects a CRT fd, not a SOCKET
	// handle) and makes every viewer connection crash with "Bad file
	// descriptor". Prefer the socket's own dup() when os.dup fails.
	oldVNCSendSocket = "        send_sock = socket.socket(fileno=os.dup(base_sock.fileno()))"
	newVNCSendSocket = "        try:\n" +
		"            send_sock = socket.socket(fileno=os.dup(base_sock.fileno()))\n" +
		"        except OSError:\n" +
		"            send_sock = base_sock.dup()"
)

// ApplyCompatibilityPatches applies runtime fixes to managed dependencies
// that are required on Windows for them to work correctly.
func ApplyCompatibilityPatches(managedDir string) error {
	if strings.TrimSpace(managedDir) == "" {
		return nil
	}
	toolsRoot := filepath.Join(managedDir, "uv-tools")
	if info, err := os.Stat(toolsRoot); err != nil || !info.IsDir() {
		return nil
	}
	var firstErr error
	_ = filepath.WalkDir(toolsRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d == nil {
			return nil
		}
		if d.IsDir() || d.Name() != "vnc_server.py" {
			return nil
		}
		if err := patchVNCSendSocket(path); err != nil && firstErr == nil {
			firstErr = err
		}
		return nil
	})
	return firstErr
}

func patchVNCSendSocket(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	raw := string(data)
	hadCRLF := strings.Contains(raw, "\r\n")
	content := strings.ReplaceAll(raw, "\r\n", "\n")
	patchedMarker := "send_sock = base_sock.dup()"
	if strings.Contains(content, patchedMarker) && strings.Contains(content, "except OSError:") {
		return nil
	}
	if !strings.Contains(content, oldVNCSendSocket) {
		// A newer pymobiledevice3 may have fixed this upstream.
		return nil
	}
	updated := strings.Replace(content, oldVNCSendSocket, newVNCSendSocket, 1)
	if hadCRLF {
		updated = strings.ReplaceAll(updated, "\n", "\r\n")
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".vnc-patch-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.WriteString(updated); err != nil {
		cleanup()
		return fmt.Errorf("patch vnc_server.py: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("patch vnc_server.py: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("patch vnc_server.py: %w", err)
	}
	_ = os.Chmod(tmpName, info.Mode().Perm())
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("patch vnc_server.py: %w", err)
	}
	return nil
}
