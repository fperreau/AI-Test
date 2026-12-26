package translator

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/fperreau/AI-Test/internal/parser"
)

func TestTranslateDockerfileFromAndEntrypoint(t *testing.T) {
	dockerfile := &parser.Dockerfile{Instructions: []parser.Instruction{
		{Type: "FROM", Content: "FROM --platform=linux/arm64 ubuntu:22.04"},
		{Type: "ENTRYPOINT", Content: "ENTRYPOINT [\"/docker-entrypoint.sh\"]"},
		{Type: "CMD", Content: "CMD [\"nginx\", \"-g\", \"daemon off;\"]"},
	}}

	got, err := TranslateDockerfile(dockerfile)
	if err != nil {
		t.Fatalf("TranslateDockerfile() error = %v", err)
	}

	wantImage := Image{Distribution: "ubuntu", Release: "22.04", Architecture: "arm64"}
	if got.Image != wantImage {
		t.Errorf("Image = %#v, want %#v", got.Image, wantImage)
	}
	wantSource := Source{Downloader: "docker-http", URL: "ubuntu:22.04"}
	if got.Source != wantSource {
		t.Errorf("Source = %#v, want %#v", got.Source, wantSource)
	}
	wantScript := "#!/bin/sh\nexec /docker-entrypoint.sh nginx -g 'daemon off;'\n"
	if got.StartupScript() != wantScript {
		t.Errorf("StartupScript() = %q, want %q", got.StartupScript(), wantScript)
	}
}

func TestTranslateDockerfileCopyReadsSources(t *testing.T) {
	sourceDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(sourceDir, "nginx.conf"), []byte("user www-data;"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(sourceDir, "website"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "website", "index.html"), []byte("<h1>Hello</h1>"), 0644); err != nil {
		t.Fatal(err)
	}

	dockerfile := &parser.Dockerfile{
		SourceDir: sourceDir,
		Instructions: []parser.Instruction{
			{Type: "FROM", Content: "FROM nginx:latest"},
			{Type: "COPY", Content: "COPY nginx.conf /etc/nginx/nginx.conf"},
			{Type: "COPY", Content: "COPY website/ /var/www/html/"},
		},
	}
	got, err := TranslateDockerfile(dockerfile)
	if err != nil {
		t.Fatalf("TranslateDockerfile() error = %v", err)
	}

	wantFiles := map[string]string{
		"/etc/nginx/nginx.conf":    "user www-data;",
		"/var/www/html/index.html": "<h1>Hello</h1>",
	}
	if !reflect.DeepEqual(got.Files, wantFiles) {
		t.Errorf("Files = %#v, want %#v", got.Files, wantFiles)
	}
	if got.Image.Distribution != "nginx" || got.Image.Release != "latest" {
		t.Errorf("Image = %#v, want nginx:latest metadata", got.Image)
	}
}

func TestTranslateDockerfileRequiresFrom(t *testing.T) {
	_, err := TranslateDockerfile(&parser.Dockerfile{Instructions: []parser.Instruction{
		{Type: "RUN", Content: "RUN echo hello"},
	}})
	if err == nil {
		t.Fatal("TranslateDockerfile() error = nil, want missing FROM error")
	}
}
