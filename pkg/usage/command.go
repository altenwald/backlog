package usage

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// GUI launches on macOS often have a minimal PATH.
func executable(name string) (string, error) {
	if p, e := exec.LookPath(name); e == nil {
		return p, nil
	}
	home, _ := os.UserHomeDir()
	for _, dir := range []string{filepath.Join(home, ".local", "bin"), "/opt/homebrew/bin", "/usr/local/bin"} {
		p := filepath.Join(dir, name)
		if s, e := os.Stat(p); e == nil && !s.IsDir() && s.Mode()&0111 != 0 {
			return p, nil
		}
	}
	return "", ErrUnavailable
}
func command(ctx context.Context, name string, args ...string) ([]byte, error) {
	path, e := executable(name)
	if e != nil {
		return nil, e
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = os.TempDir()
	cmd.WaitDelay = time.Second
	pipe, e := cmd.StdoutPipe()
	if e != nil {
		return nil, e
	}
	cmd.Stderr = io.Discard
	if e = cmd.Start(); e != nil {
		return nil, e
	}
	const limit = 4 << 20
	data, e := io.ReadAll(io.LimitReader(pipe, limit+1))
	if len(data) > limit {
		e = ErrUnavailable
	}
	if e != nil {
		cmd.Process.Kill()
	}
	wait := cmd.Wait()
	if e != nil {
		return nil, e
	}
	if wait != nil {
		return nil, ErrUnavailable
	}
	return data, nil
}
