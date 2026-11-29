package plan

import (
	"archive/zip"
	"bufio"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

const maxWheelBytes int64 = 128 << 20

var requirementName = regexp.MustCompile(`^\s*([A-Za-z0-9_.-]+)`)

type WheelMetadata struct {
	Name         string
	Version      string
	Dependencies []string
}

func ValidateWheel(filename string) (WheelMetadata, error) {
	base := filepath.Base(filename)
	m := wheelPattern.FindStringSubmatch(base)
	if m == nil || !wheelCompatible(base) {
		return WheelMetadata{}, fmt.Errorf("unsupported wheel filename %s", base)
	}
	zr, err := zip.OpenReader(filename)
	if err != nil {
		return WheelMetadata{}, err
	}
	defer zr.Close()
	if len(zr.File) > 10000 {
		return WheelMetadata{}, errors.New("wheel has too many entries")
	}
	var total uint64
	var metadata *zip.File
	var wheelInfo *zip.File
	var recordFound bool
	for _, f := range zr.File {
		name := f.Name
		if strings.HasPrefix(name, "/") || strings.Contains(name, "\\") || path.Clean(name) != strings.TrimSuffix(name, "/") || strings.HasPrefix(name, "../") || name == ".." {
			return WheelMetadata{}, fmt.Errorf("unsafe wheel entry %q", name)
		}
		if !f.Mode().IsRegular() && !f.FileInfo().IsDir() {
			return WheelMetadata{}, fmt.Errorf("unsafe wheel entry type %q", name)
		}
		total += f.UncompressedSize64
		if total > uint64(maxWheelBytes) {
			return WheelMetadata{}, errors.New("wheel expands beyond limit")
		}
		if strings.HasSuffix(name, ".dist-info/METADATA") {
			if metadata != nil {
				return WheelMetadata{}, errors.New("wheel has multiple METADATA files")
			}
			metadata = f
		}
		if strings.HasSuffix(name, ".dist-info/WHEEL") {
			if wheelInfo != nil {
				return WheelMetadata{}, errors.New("wheel has multiple WHEEL files")
			}
			wheelInfo = f
		}
		if strings.HasSuffix(name, ".dist-info/RECORD") {
			recordFound = true
		}
	}
	if metadata == nil || wheelInfo == nil || !recordFound {
		return WheelMetadata{}, errors.New("wheel is missing METADATA, WHEEL, or RECORD")
	}
	if wheelInfo.UncompressedSize64 > 1<<20 {
		return WheelMetadata{}, errors.New("WHEEL metadata exceeds 1 MiB")
	}
	wheelReader, err := wheelInfo.Open()
	if err != nil {
		return WheelMetadata{}, err
	}
	wheelData, err := io.ReadAll(io.LimitReader(wheelReader, 1<<20+1))
	wheelReader.Close()
	if err != nil {
		return WheelMetadata{}, err
	}
	parts := strings.Split(strings.TrimSuffix(base, ".whl"), "-")
	wantTag := strings.Join(parts[len(parts)-3:], "-")
	if !strings.Contains(string(wheelData), "Tag: "+wantTag+"\n") {
		return WheelMetadata{}, fmt.Errorf("WHEEL tag does not match filename %s", base)
	}
	if metadata.UncompressedSize64 > 1<<20 {
		return WheelMetadata{}, errors.New("wheel METADATA exceeds 1 MiB")
	}
	r, err := metadata.Open()
	if err != nil {
		return WheelMetadata{}, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, 1<<20+1))
	if err != nil {
		return WheelMetadata{}, err
	}
	if len(data) > 1<<20 {
		return WheelMetadata{}, errors.New("wheel METADATA exceeds 1 MiB")
	}
	result := WheelMetadata{}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "Name: "):
			result.Name = Canonical(strings.TrimSpace(strings.TrimPrefix(line, "Name: ")))
		case strings.HasPrefix(line, "Version: "):
			result.Version = strings.TrimSpace(strings.TrimPrefix(line, "Version: "))
		case strings.HasPrefix(line, "Requires-Dist: "):
			value := strings.TrimSpace(strings.TrimPrefix(line, "Requires-Dist: "))
			parts := strings.SplitN(value, ";", 2)
			if len(parts) == 2 {
				marker := strings.TrimSpace(parts[1])
				if strings.Contains(marker, "extra ==") || strings.Contains(marker, "extra==") {
					continue
				}
				return WheelMetadata{}, fmt.Errorf("unsupported dependency marker %q in %s", marker, base)
			}
			d := requirementName.FindStringSubmatch(parts[0])
			if d == nil {
				return WheelMetadata{}, fmt.Errorf("invalid Requires-Dist %q", value)
			}
			result.Dependencies = append(result.Dependencies, Canonical(d[1]))
		}
	}
	if err := scanner.Err(); err != nil {
		return WheelMetadata{}, err
	}
	if result.Name != Canonical(m[1]) || result.Version != m[2] {
		return WheelMetadata{}, fmt.Errorf("wheel metadata does not match filename %s", base)
	}
	return result, nil
}

func ValidateWheelForPython(filename, python string) (WheelMetadata, error) {
	if !wheelCompatibleForPython(filepath.Base(filename), python) {
		return WheelMetadata{}, fmt.Errorf("wheel %s is not compatible with CPython %s", filepath.Base(filename), python)
	}
	return ValidateWheel(filename)
}
