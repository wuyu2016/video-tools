package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseValue(t *testing.T) {
	cases := map[string]string{
		"plain":      "plain",
		"\"quoted\"": "quoted",
		"'single'":   "single",
		"  spaced  ": "spaced",
		"":           "",
	}
	for in, want := range cases {
		if got := parseValue(in); got != want {
			t.Errorf("parseValue(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLoadFileSetsAndDoesNotOverride(t *testing.T) {
	const key = "VIDEO_TOOLS_DOTENV_TEST_KEY"
	const existing = "VIDEO_TOOLS_DOTENV_EXISTING"
	_ = os.Unsetenv(key)
	t.Cleanup(func() { _ = os.Unsetenv(key) })
	t.Setenv(existing, "fromenv")

	dir := t.TempDir()
	p := filepath.Join(dir, ".env")
	content := "# comment\n" + key + "=hello\n" + existing + "=fromdotenv\nexport QUOTED=" + `"q v"` + "\n"
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := loadFile(p); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv(key); got != "hello" {
		t.Errorf("key = %q, want hello", got)
	}
	if got := os.Getenv(existing); got != "fromenv" {
		t.Errorf("existing should win, got %q", got)
	}
	if got := os.Getenv("QUOTED"); got != "q v" {
		t.Errorf("QUOTED = %q, want 'q v'", got)
	}
}
