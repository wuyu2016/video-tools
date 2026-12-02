// Package config loads configuration from .env files into the process
// environment. Real environment variables always take precedence, so deployed
// environments can override the file. Aimed at keeping endpoints out of code.
package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// LoadDotEnv loads .env from the executable directory and the current working
// directory (in that order). Existing process env is never overridden. It
// returns the paths that were successfully loaded.
func LoadDotEnv() []string {
	var loaded []string
	seen := map[string]bool{}
	for _, dir := range searchDirs() {
		p := filepath.Join(dir, ".env")
		if seen[p] {
			continue
		}
		seen[p] = true
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if err := loadFile(p); err == nil {
			loaded = append(loaded, p)
		}
	}
	return loaded
}

func searchDirs() []string {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		if resolved, e := filepath.EvalSymlinks(exe); e == nil {
			exe = resolved
		}
		dirs = append(dirs, filepath.Dir(exe))
	}
	if cwd, err := os.Getwd(); err == nil {
		dirs = append(dirs, cwd)
	}
	return dirs
}

// loadFile parses KEY=VALUE pairs and sets them only when not already present.
func loadFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		_ = os.Setenv(key, parseValue(val))
	}
	return sc.Err()
}

func parseValue(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 {
		if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
			return v[1 : len(v)-1]
		}
	}
	return v
}
