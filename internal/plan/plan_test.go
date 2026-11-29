package plan

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) string {
	t.Helper()
	return filepath.Join("..", "..", "fixtures", "regression.yaml")
}

func TestFixturePlanAndStaging(t *testing.T) {
	c, err := Load(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if c.Limits.TimeoutSeconds != 60 {
		t.Fatalf("unexpected timeout %d", c.Limits.TimeoutSeconds)
	}
	s, err := Stage(c)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(s.Root)
	if info, err := os.Stat(s.Root); err != nil || info.Mode().Perm() != 0700 {
		t.Fatalf("staging root must be private: %v %v", info, err)
	}
	if err := s.Verify(); err != nil {
		t.Fatal(err)
	}
	if len(s.Identity.ProjectSHA256) != 64 || len(s.Identity.BaselineSHA256) != 64 {
		t.Fatal("missing digest")
	}
	if err := os.WriteFile(s.Command, []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Verify(); err == nil {
		t.Fatal("changed staged command was accepted")
	}
}

func TestMultiProjectPlanStagesIndependentCommands(t *testing.T) {
	c, err := Load(filepath.Join("..", "..", "fixtures", "multi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Projects) != 2 || c.Concurrency != 2 {
		t.Fatalf("unexpected multi-project plan: %+v", c)
	}
	first, err := StageProject(c, c.Projects[0])
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(first.Root)
	second, err := StageProject(c, c.Projects[1])
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(second.Root)
	if first.Root == second.Root || first.Identity.CommandSHA256 == second.Identity.CommandSHA256 {
		t.Fatal("project stages are not independent")
	}
	if first.Identity.ProjectSHA256 != second.Identity.ProjectSHA256 || first.Identity.LockSHA256 != second.Identity.LockSHA256 {
		t.Fatal("shared fixture inputs changed across project stages")
	}
	c.Projects[1].Name = c.Projects[0].Name
	if err := c.Validate(); err == nil {
		t.Fatal("duplicate project names accepted")
	}
	c.Projects[1].Name = "other"
	c.Concurrency = 9
	if err := c.Validate(); err == nil {
		t.Fatal("unbounded concurrency accepted")
	}
	c.Concurrency = 2
	c.OverallTimeoutSeconds = -1
	if err := c.Validate(); err == nil {
		t.Fatal("invalid overall deadline accepted")
	}
}

func TestJUnitPathStaysInsideProject(t *testing.T) {
	for _, path := range []string{"/tmp/out.xml", "../out.xml", "sub/../../out.xml", "."} {
		c, err := Load(fixture(t))
		if err != nil {
			t.Fatal(err)
		}
		c.Projects[0].JUnitPath = path
		if err := c.Validate(); err == nil {
			t.Fatalf("accepted unsafe junit_path %q", path)
		}
	}
	c, err := Load(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	c.Projects[0].JUnitPath = "reports/results.xml"
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmationPolicyIsBounded(t *testing.T) {
	c, err := Load(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if c.ConfirmRuns != 1 {
		t.Fatalf("default confirmation count = %d", c.ConfirmRuns)
	}
	c.ConfirmRuns = 6
	if err := c.Validate(); err == nil {
		t.Fatal("unbounded confirmation count accepted")
	}
	c.ConfirmRuns = -1
	if err := c.Validate(); err == nil {
		t.Fatal("negative confirmation count accepted")
	}
}

func TestPython313SelectionAndWheelTags(t *testing.T) {
	c, err := Load(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	c.Python = "3.13"
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	staged, err := Stage(c)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(staged.Root)
	if !wheelCompatibleForPython("demo-1.0.0-cp313-cp313-manylinux_2_17_x86_64.whl", "3.13") || wheelCompatibleForPython("demo-1.0.0-cp313-cp313-manylinux_2_17_x86_64.whl", "3.12") {
		t.Fatal("CPython 3.13 wheel tag selection is incorrect")
	}
	c.Python = "3.14"
	if err := c.Validate(); err == nil {
		t.Fatal("unsupported Python version accepted")
	}
}

func TestDefaultOverallDeadlineRemainsFinite(t *testing.T) {
	c, err := Load(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	c.Limits.TimeoutSeconds = 3600
	c.Projects = make([]Project, 32)
	for i := range c.Projects {
		c.Projects[i] = Project{Name: string(rune('a' + i)), LocalPath: filepath.Join("..", "..", "fixtures", "project"), Command: []string{"python"}}
	}
	c.OverallTimeoutSeconds = 0
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.OverallTimeoutSeconds != 86400 {
		t.Fatalf("default overall deadline = %d", c.OverallTimeoutSeconds)
	}
}

func TestStrictConfigAndFiniteLimits(t *testing.T) {
	base, err := os.ReadFile(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"unknown key":          string(base) + "\nunknown_field: true\n",
		"zero project command": strings.Replace(string(base), "command: [python, -m, unittest, discover, -s, tests]", "command: []", 1),
		"missing local path":   strings.Replace(string(base), "local_path: project", "local_path: ''", 1),
		"unsupported python":   strings.Replace(string(base), "3.12", "3.10", 1),
		"unbounded timeout":    strings.Replace(string(base), "timeout_seconds: 60", "timeout_seconds: -1", 1),
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(filepath.Dir(fixture(t)), "bad-plan-tmp.yaml")
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			defer os.Remove(path)
			if _, err := Load(path); err == nil {
				t.Fatal("invalid plan accepted")
			}
		})
	}
}

func TestLockRejectsUnpinnedAndDuplicates(t *testing.T) {
	for _, content := range []string{"demo>=1", "demo==1 --hash=sha256:" + strings.Repeat("a", 64) + "\ndemo==2 --hash=sha256:" + strings.Repeat("b", 64)} {
		path := filepath.Join(t.TempDir(), "lock")
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := ParseLock(path); err == nil {
			t.Fatalf("accepted %q", content)
		}
	}
}

func TestRejectsEscapingSymlink(t *testing.T) {
	c, err := Load(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	if err := os.Symlink("/etc/passwd", filepath.Join(project, "escape")); err != nil {
		t.Fatal(err)
	}
	c.Projects[0].LocalPath = project
	if _, err := Stage(c); err == nil {
		t.Fatal("escaping symlink accepted")
	}
}

func TestProjectDigestIndependentOfLocation(t *testing.T) {
	c, err := Load(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	first, err := Stage(c)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(first.Root)
	destination := filepath.Join(t.TempDir(), "other-project")
	if err := os.Mkdir(destination, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := copyTree(c.Projects[0].LocalPath, destination); err != nil {
		t.Fatal(err)
	}
	c.Projects[0].LocalPath = destination
	second, err := Stage(c)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(second.Root)
	if first.Identity.ProjectSHA256 != second.Identity.ProjectSHA256 {
		t.Fatal("project digest depends on source path")
	}
}

func TestChangedStagedProjectRejected(t *testing.T) {
	c, err := Load(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	s, err := Stage(c)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(s.Root)
	file := filepath.Join(s.Project, "tests", "test_behavior.py")
	if err := os.WriteFile(file, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Verify(); err == nil {
		t.Fatal("changed project accepted")
	}
}

func TestOversizedProjectRejected(t *testing.T) {
	c, err := Load(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	file := filepath.Join(project, "huge.bin")
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(maxProjectBytes + 1); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	c.Projects[0].LocalPath = project
	if _, err := Stage(c); err == nil {
		t.Fatal("oversized project accepted")
	}
}

func TestTamperedLockedWheelRejected(t *testing.T) {
	c, err := Load(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	wheelhouse := t.TempDir()
	name := "helper_pkg-1.0.0-py3-none-any.whl"
	data, err := os.ReadFile(filepath.Join(c.Wheelhouse, name))
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] ^= 1
	if err := os.WriteFile(filepath.Join(wheelhouse, name), data, 0600); err != nil {
		t.Fatal(err)
	}
	c.Wheelhouse = wheelhouse
	if _, err := Stage(c); err == nil {
		t.Fatal("tampered locked wheel accepted")
	}
}

func TestMissingLockedWheelRejected(t *testing.T) {
	c, err := Load(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	c.Wheelhouse = t.TempDir()
	if _, err := Stage(c); err == nil {
		t.Fatal("missing locked wheel accepted")
	}
}

func TestUnpinnedDependencyClosureRejected(t *testing.T) {
	c, err := Load(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	wheelhouse := t.TempDir()
	name := "helper_pkg-1.0.0-py3-none-any.whl"
	path := filepath.Join(wheelhouse, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for entry, content := range map[string]string{
		"helper_pkg/__init__.py":              "",
		"helper_pkg-1.0.0.dist-info/METADATA": "Metadata-Version: 2.1\nName: helper-pkg\nVersion: 1.0.0\nRequires-Dist: missing-pkg>=1\n",
		"helper_pkg-1.0.0.dist-info/WHEEL":    "Wheel-Version: 1.0\nTag: py3-none-any\n",
		"helper_pkg-1.0.0.dist-info/RECORD":   "",
	} {
		w, e := z.Create(entry)
		if e != nil {
			t.Fatal(e)
		}
		if _, e := w.Write([]byte(content)); e != nil {
			t.Fatal(e)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	hash, err := Digest(path)
	if err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(t.TempDir(), "requirements.lock")
	if err := os.WriteFile(lock, []byte("helper-pkg==1.0.0 --hash=sha256:"+hash+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c.Lock = lock
	c.Wheelhouse = wheelhouse
	if _, err := Stage(c); err == nil {
		t.Fatal("unpinned dependency accepted")
	}
}
