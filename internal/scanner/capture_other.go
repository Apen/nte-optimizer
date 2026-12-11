//go:build !windows

package scanner

import (
	"context"
	"fmt"
	"time"
)

func captureLoginAutoWithProgressAndRecovery(context.Context, string, string, time.Duration, bool, func(string, string)) (string, error) {
	return "", fmt.Errorf("guided capture is available only on Windows")
}

func captureMode(context.Context, string) error {
	return fmt.Errorf("capture is available only on Windows")
}
