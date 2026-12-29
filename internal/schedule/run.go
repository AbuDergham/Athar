//go:build windows || linux

package schedule

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// timeout bounds one call of the system's tool.
const timeout = 20 * time.Second

// run runs a system tool and returns its output; an error holds the text the
// tool printed.
var run = func(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	text := strings.TrimSpace(strings.ToValidUTF8(string(out), "?"))
	if err != nil && text != "" {
		err = errors.New(text)
	}
	return text, err
}
