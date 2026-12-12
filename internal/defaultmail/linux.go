//go:build linux

package defaultmail

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// On Linux the desktop's own xdg-mime records the default, by the desktop file Inkling's
// package installs.
const desktopFile = "inkling.desktop"

func here() system {
	return system{is: isDefault, make: makeDefault}
}

func isDefault() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "xdg-mime", "query", "default", "x-scheme-handler/mailto").Output()
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(out)) == desktopFile, nil
}

func makeDefault() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "xdg-mime", "default", desktopFile, "x-scheme-handler/mailto").Run()
}
