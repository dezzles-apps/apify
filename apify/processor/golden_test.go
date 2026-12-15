package processor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func assertGeneratedGolden(t *testing.T, actual map[string]string, dir string) {
	t.Helper()
	fixtures, err := filepath.Glob(filepath.Join(dir, "*.golden"))
	if err != nil {
		t.Fatal(err)
	}
	if len(fixtures) != len(actual) {
		t.Errorf("got %d generated files; want %d golden files in %s", len(actual), len(fixtures), dir)
	}
	for _, path := range fixtures {
		name := strings.TrimSuffix(filepath.Base(path), ".golden")
		expected, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		source, ok := actual[name]
		if !ok {
			t.Errorf("missing generated file %q", name)
		} else if source != string(expected) {
			t.Errorf("generated file %q differs from %s\n got:\n%s\nwant:\n%s", name, path, source, expected)
		}
	}
}
