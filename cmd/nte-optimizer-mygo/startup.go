package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"nte-optimizer/internal/datafiles"
	"nte-optimizer/internal/locale"
)

func resolveNativeRoot(requested string) (string, error) {
	executable, _ := os.Executable()
	working, _ := os.Getwd()
	return findNativeRoot(requested, executable, working)
}

func findNativeRoot(requested, executable, working string) (string, error) {
	valid := func(root string) bool {
		layout := datafiles.New(filepath.Join(root, "data"))
		config, err := os.Stat(layout.Config())
		if err != nil || config.IsDir() {
			return false
		}
		targets, err := os.Stat(layout.TargetsDir())
		return err == nil && targets.IsDir()
	}
	if requested != "" {
		root, err := filepath.Abs(requested)
		if err != nil {
			return "", err
		}
		if !valid(root) {
			return "", fmt.Errorf("cannot locate optimizer data in project directory %q", root)
		}
		return root, nil
	}
	candidates := []string{working}
	if executable != "" {
		candidates = append([]string{filepath.Dir(executable)}, candidates...)
	}
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		for depth := 0; depth < 4; depth++ {
			if valid(candidate) {
				return candidate, nil
			}
			parent := filepath.Dir(candidate)
			if parent == candidate {
				break
			}
			candidate = parent
		}
	}
	return "", fmt.Errorf("cannot locate optimizer data from the executable or current directory")
}

func persistentWorkspace() (string, error) {
	root := os.Getenv("LOCALAPPDATA")
	if root == "" {
		value, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		root = value
	}
	classic := filepath.Join(root, "NTE Optimizer")
	for _, candidate := range []string{classic, filepath.Join(root, "NTE Optimizer MyGo")} {
		info, err := os.Stat(candidate)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("inspect account workspace: %w", err)
		}
		if !info.IsDir() {
			return "", fmt.Errorf("account workspace is not a directory: %s", candidate)
		}
		return candidate, nil
	}
	return classic, nil
}

func startupLanguage(workspace, requested string) string {
	if requested != "" {
		return locale.Normalize(requested)
	}
	saved, err := os.ReadFile(filepath.Join(workspace, "mygo-language"))
	if err != nil && !os.IsNotExist(err) {
		log.Print(err)
	}
	return locale.Normalize(string(saved))
}
