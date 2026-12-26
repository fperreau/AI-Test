package optimizer

import (
	"strings"
	"testing"

	"github.com/fperreau/AI-Test/internal/translator"
)

func TestOptimizeYAMLWritesCurrentDistrobuilderSections(t *testing.T) {
	intermediate := &translator.YAMLIntermediate{
		Image: translator.Image{
			Distribution: "ubuntu",
			Release:      "22.04",
			Architecture: "amd64",
		},
		Source: translator.Source{
			Downloader: "docker-http",
			URL:        "ubuntu:22.04",
		},
		PackageManager: "apt",
		Files: map[string]string{
			"/z-last":  "last",
			"/a-first": "first",
		},
		Entrypoint: &translator.Command{Args: []string{"/init"}},
		Scripts:    []string{"echo one", "echo two"},
	}

	got, err := OptimizeYAML(intermediate)
	if err != nil {
		t.Fatalf("OptimizeYAML() error = %v", err)
	}

	checks := []string{
		"source:\n  downloader: \"docker-http\"\n  url: \"ubuntu:22.04\"",
		"packages:\n  manager: \"apt\"",
		"targets:\n  incus: {}",
		"  - generator: dump\n    path: \"/usr/local/bin/docker-entrypoint\"\n    mode: \"0755\"",
		"exec /init",
		"  - trigger: post-unpack\n    action: |",
		"echo one && echo two",
	}
	for _, check := range checks {
		if !strings.Contains(got, check) {
			t.Errorf("OptimizeYAML() missing %q\n%s", check, got)
		}
	}
	if strings.Contains(got, "post_files") || strings.Contains(got, "post_scripts") || strings.Contains(got, "arch:") {
		t.Errorf("OptimizeYAML() contains legacy keys\n%s", got)
	}
	if strings.Index(got, "/a-first") > strings.Index(got, "/z-last") {
		t.Errorf("OptimizeYAML() files are not sorted\n%s", got)
	}
}
