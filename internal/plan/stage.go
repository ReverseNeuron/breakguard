package plan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const maxProjectBytes int64 = 64 << 20

type Staged struct {
	Root      string
	Project   string
	Wheels    string
	Lock      string
	Baseline  string
	Candidate string
	Command   string
	JUnitPath string
	Identity  Identity
}

func Stage(c Config) (_ Staged, err error) {
	return StageProject(c, c.Projects[0])
}

func StageProject(c Config, selected Project) (_ Staged, err error) {
	root, err := os.MkdirTemp("", "breakguard-")
	if err != nil {
		return Staged{}, err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(root)
		}
	}()
	project := filepath.Join(root, "project")
	if err = os.Mkdir(project, 0700); err != nil {
		return Staged{}, err
	}
	projectHash, err := copyTree(selected.LocalPath, project)
	if err != nil {
		return Staged{}, err
	}
	if selected.ExpectedSHA256 != "" && projectHash != selected.ExpectedSHA256 {
		return Staged{}, fmt.Errorf("GitHub project cache changed after verification")
	}
	projectAddressed := filepath.Join(root, "project-"+projectHash)
	if err = os.Rename(project, projectAddressed); err != nil {
		return Staged{}, err
	}
	project = projectAddressed
	wheels := filepath.Join(root, "wheels")
	if err = os.Mkdir(wheels, 0700); err != nil {
		return Staged{}, err
	}
	baselineDir := filepath.Join(root, "baseline")
	candidateDir := filepath.Join(root, "candidate")
	for _, dir := range []string{baselineDir, candidateDir} {
		if err = os.Mkdir(dir, 0700); err != nil {
			return Staged{}, err
		}
	}
	lock := filepath.Join(root, "requirements.lock")
	lh, err := copyRegular(c.Lock, lock)
	if err != nil {
		return Staged{}, err
	}
	baseline := filepath.Join(baselineDir, filepath.Base(c.Baseline))
	candidate := filepath.Join(candidateDir, filepath.Base(c.Candidate))
	if _, err = copyRegular(c.Baseline, baseline); err != nil {
		return Staged{}, err
	}
	if _, err = copyRegular(c.Candidate, candidate); err != nil {
		return Staged{}, err
	}
	if _, err = ValidateWheelForPython(baseline, c.Python); err != nil {
		return Staged{}, err
	}
	if _, err = ValidateWheelForPython(candidate, c.Python); err != nil {
		return Staged{}, err
	}
	pins, err := ParseLock(lock)
	if err != nil {
		return Staged{}, err
	}
	known := map[string]bool{Canonical(c.Package): true}
	for _, pin := range pins {
		known[pin.Name] = true
	}
	for _, pin := range pins {
		if pin.Name == Canonical(c.Package) {
			return Staged{}, fmt.Errorf("target package %s must not appear in non-target lock", pin.Name)
		}
		entries, e := os.ReadDir(c.Wheelhouse)
		if e != nil {
			return Staged{}, e
		}
		found := false
		for _, entry := range entries {
			if !entry.Type().IsRegular() {
				continue
			}
			m := wheelPattern.FindStringSubmatch(entry.Name())
			if m == nil || Canonical(m[1]) != pin.Name || m[2] != pin.Version {
				continue
			}
			if !wheelCompatibleForPython(entry.Name(), c.Python) {
				continue
			}
			src := filepath.Join(c.Wheelhouse, entry.Name())
			digest, e := Digest(src)
			if e != nil {
				return Staged{}, e
			}
			if digest != pin.Hash {
				continue
			}
			copiedDigest, copyErr := copyRegular(src, filepath.Join(wheels, entry.Name()))
			if copyErr != nil {
				return Staged{}, copyErr
			}
			if copiedDigest != pin.Hash {
				return Staged{}, fmt.Errorf("wheel %s changed during staging", entry.Name())
			}
			meta, e := ValidateWheel(filepath.Join(wheels, entry.Name()))
			if e != nil {
				return Staged{}, e
			}
			for _, dep := range meta.Dependencies {
				if !known[dep] {
					return Staged{}, fmt.Errorf("non-target wheel %s requires unpinned %s", pin.Name, dep)
				}
			}
			found = true
			break
		}
		if !found {
			return Staged{}, fmt.Errorf("no verified compatible wheel for %s==%s", pin.Name, pin.Version)
		}
	}
	bh, err := Digest(baseline)
	if err != nil {
		return Staged{}, err
	}
	ch, err := Digest(candidate)
	if err != nil {
		return Staged{}, err
	}
	if c.BaselineExpectedSHA256 != "" && bh != c.BaselineExpectedSHA256 {
		return Staged{}, fmt.Errorf("baseline wheel changed after PyPI verification")
	}
	if c.CandidateExpectedSHA256 != "" && ch != c.CandidateExpectedSHA256 {
		return Staged{}, fmt.Errorf("candidate wheel changed after PyPI verification")
	}
	addressedBaselineDir := filepath.Join(root, "wheel-"+bh)
	if err = os.Rename(baselineDir, addressedBaselineDir); err != nil {
		return Staged{}, err
	}
	baseline = filepath.Join(addressedBaselineDir, filepath.Base(baseline))
	if bh == ch && filepath.Base(candidate) == filepath.Base(baseline) {
		if err = os.RemoveAll(candidateDir); err != nil {
			return Staged{}, err
		}
		candidate = baseline
	} else {
		addressedCandidateDir := filepath.Join(root, "wheel-"+ch)
		if addressedCandidateDir == addressedBaselineDir {
			addressedCandidateDir += "-candidate"
		}
		if err = os.Rename(candidateDir, addressedCandidateDir); err != nil {
			return Staged{}, err
		}
		candidate = filepath.Join(addressedCandidateDir, filepath.Base(candidate))
	}
	command := filepath.Join(root, "command.json")
	commandJSON, err := json.Marshal(selected.Command)
	if err != nil {
		return Staged{}, err
	}
	if err = os.WriteFile(command, commandJSON, 0600); err != nil {
		return Staged{}, err
	}
	wh, err := hashTree(wheels)
	if err != nil {
		return Staged{}, err
	}
	addressedWheelhouse := filepath.Join(root, "wheelhouse-"+wh)
	if err = os.Rename(wheels, addressedWheelhouse); err != nil {
		return Staged{}, err
	}
	wheels = addressedWheelhouse
	cmdHash, err := Digest(command)
	if err != nil {
		return Staged{}, err
	}
	return Staged{Root: root, Project: project, Wheels: wheels, Lock: lock, Baseline: baseline, Candidate: candidate, Command: command, JUnitPath: selected.JUnitPath, Identity: Identity{ProjectSHA256: projectHash, ProjectRepo: selected.GithubRepo, ProjectCommit: selected.GithubCommit, ProjectArchiveSHA256: selected.ArchiveSHA256, BaselineSHA256: bh, CandidateSHA256: ch, LockSHA256: lh, WheelhouseSHA256: wh, CommandSHA256: cmdHash, RunnerImage: c.RunnerImage}}, nil
}

func wheelCompatible(name string) bool {
	return wheelCompatibleForPython(name, "3.12") || wheelCompatibleForPython(name, "3.13")
}

func wheelCompatibleForPython(name, python string) bool {
	parts := strings.Split(strings.TrimSuffix(name, ".whl"), "-")
	if len(parts) < 5 {
		return false
	}
	pythonTag, abi, platform := parts[len(parts)-3], parts[len(parts)-2], parts[len(parts)-1]
	minor := strings.ReplaceAll(python, ".", "")
	if minor != "312" && minor != "313" {
		return false
	}
	tagCompatible := pythonTag == "py3" || pythonTag == "py"+minor || pythonTag == "cp"+minor
	if python == "3.13" && pythonTag == "cp312" && abi == "abi3" {
		tagCompatible = true
	}
	if platform == "any" {
		return tagCompatible && (abi == "none" || abi == "abi3")
	}
	arch := "x86_64"
	if runtime.GOARCH == "arm64" {
		arch = "aarch64"
	}
	return tagCompatible && (abi == "cp"+minor || abi == "abi3") && strings.HasSuffix(platform, "_"+arch) && (strings.HasPrefix(platform, "manylinux") || strings.HasPrefix(platform, "linux") || strings.HasPrefix(platform, "musllinux"))
}

func copyRegular(src, dst string) (string, error) {
	info, err := os.Lstat(src)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not regular", src)
	}
	root, err := os.OpenRoot(filepath.Dir(src))
	if err != nil {
		return "", err
	}
	defer root.Close()
	in, err := root.Open(filepath.Base(src))
	if err != nil {
		return "", err
	}
	defer in.Close()
	hash, _, err := copyOpenedRegular(in, dst, maxWheelBytes)
	return hash, err
}

func copyOpenedRegular(in *os.File, dst string, maxBytes int64) (string, int64, error) {
	info, err := in.Stat()
	if err != nil {
		return "", 0, err
	}
	if !info.Mode().IsRegular() {
		return "", 0, fmt.Errorf("%s is not regular", in.Name())
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", 0, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(in, maxBytes+1))
	closeErr := out.Close()
	if err != nil {
		return "", 0, err
	}
	if closeErr != nil {
		return "", 0, closeErr
	}
	if n > maxBytes {
		return "", 0, fmt.Errorf("%s exceeds %d bytes", in.Name(), maxBytes)
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func copyTree(src, dst string) (string, error) {
	root, err := os.OpenRoot(src)
	if err != nil {
		return "", err
	}
	defer root.Close()
	var files []string
	var size int64
	err = filepath.WalkDir(src, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		rel, e := filepath.Rel(src, path)
		if e != nil {
			return e
		}
		if rel == "." {
			return nil
		}
		if rel == ".git" || strings.HasPrefix(rel, ".git"+string(filepath.Separator)) || rel == "__pycache__" || strings.Contains(rel, string(filepath.Separator)+"__pycache__"+string(filepath.Separator)) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlinks in project snapshot are unsupported: %s", rel)
		}
		if d.IsDir() {
			return os.Mkdir(filepath.Join(dst, rel), 0700)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unsupported project file type: %s", rel)
		}
		in, e := root.Open(rel)
		if e != nil {
			return e
		}
		_, copied, copyErr := copyOpenedRegular(in, filepath.Join(dst, rel), maxProjectBytes-size)
		closeErr := in.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		size += copied
		files = append(files, rel)
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(files)
	h := sha256.New()
	for _, rel := range files {
		digest, e := Digest(filepath.Join(dst, rel))
		if e != nil {
			return "", e
		}
		fmt.Fprintf(h, "%d:%s:%s\n", len(rel), filepath.ToSlash(rel), digest)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s Staged) Verify() error {
	ph, err := hashTree(s.Project)
	if err != nil {
		return err
	}
	if ph != s.Identity.ProjectSHA256 {
		return fmt.Errorf("staged project changed after validation")
	}
	wh, err := hashTree(s.Wheels)
	if err != nil {
		return err
	}
	if wh != s.Identity.WheelhouseSHA256 {
		return fmt.Errorf("staged wheelhouse changed after validation")
	}
	for path, want := range map[string]string{s.Baseline: s.Identity.BaselineSHA256, s.Candidate: s.Identity.CandidateSHA256, s.Lock: s.Identity.LockSHA256} {
		got, e := Digest(path)
		if e != nil {
			return e
		}
		if got != want {
			return fmt.Errorf("staged input changed after validation: %s", filepath.Base(path))
		}
	}
	cmd, err := Digest(s.Command)
	if err != nil {
		return err
	}
	if cmd != s.Identity.CommandSHA256 {
		return fmt.Errorf("staged command changed after validation")
	}
	return nil
}

func hashTree(root string) (string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("invalid staged file")
		}
		rel, e := filepath.Rel(root, path)
		if e != nil {
			return e
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(files)
	h := sha256.New()
	for _, rel := range files {
		digest, e := Digest(filepath.Join(root, rel))
		if e != nil {
			return "", e
		}
		fmt.Fprintf(h, "%d:%s:%s\n", len(rel), filepath.ToSlash(rel), digest)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
