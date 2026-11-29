package plan

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestFixtureWheelsValidate(t *testing.T) {
	for _, name := range []string{"demo_lib-1.0.0-py3-none-any.whl", "demo_lib-2.0.0-py3-none-any.whl"} {
		path := filepath.Join("..", "..", "fixtures", "wheelhouse", name)
		meta, err := ValidateWheel(path)
		if err != nil {
			t.Fatal(err)
		}
		if meta.Name != "demo-lib" {
			t.Fatalf("wrong identity: %+v", meta)
		}
	}
}

func TestWheelRejectsTraversal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo_lib-1.0.0-py3-none-any.whl")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	w, err := z.Create("../escape")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("bad")); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateWheel(path); err == nil {
		t.Fatal("traversal accepted")
	}
}

func TestMetadataIdentityMismatch(t *testing.T) {
	source := filepath.Join("..", "..", "fixtures", "wheelhouse", "demo_lib-1.0.0-py3-none-any.whl")
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "demo_lib-9.0.0-py3-none-any.whl")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateWheel(path); err == nil {
		t.Fatal("metadata mismatch accepted")
	}
}
