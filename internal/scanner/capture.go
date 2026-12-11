package scanner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type captureDiagnosticError struct {
	code string
	err  error
}

func (e *captureDiagnosticError) Error() string { return e.err.Error() }
func (e *captureDiagnosticError) Unwrap() error { return e.err }

func captureFailureCode(err error) string {
	var diagnostic *captureDiagnosticError
	if errors.As(err, &diagnostic) {
		return diagnostic.code
	}
	return "capture_failed"
}

func removeCaptureFiles(pcap string) error {
	paths := []string{pcap, strings.TrimSuffix(pcap, filepath.Ext(pcap)) + ".etl"}
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove capture %s: %w", filepath.Base(path), err)
		}
	}
	return nil
}
