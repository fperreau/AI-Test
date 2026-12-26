package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNginxConversion(t *testing.T) {
	tempDir := t.TempDir()
	dockerfileContent := `FROM ubuntu:22.04

RUN apt-get update && apt-get install -y \
    nginx \
    && rm -rf /var/lib/apt/lists/*

COPY nginx.conf /etc/nginx/nginx.conf
COPY website/ /var/www/html/
EXPOSE 80
ENTRYPOINT ["/docker-entrypoint.sh"]
CMD ["nginx", "-g", "daemon off;"]`

	dockerfilePath := filepath.Join(tempDir, "Dockerfile")
	require.NoError(t, os.WriteFile(dockerfilePath, []byte(dockerfileContent), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(tempDir, "nginx.conf"), []byte("user www-data;\nworker_processes auto;"), 0644))
	require.NoError(t, os.Mkdir(filepath.Join(tempDir, "website"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(tempDir, "website", "index.html"), []byte("<h1>Success!</h1>"), 0644))

	cmd := exec.Command("go", "run", "main.go", dockerfilePath)
	cmd.Dir = "../.."
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, string(output))
	yaml := string(output)

	require.Contains(t, yaml, "image:\n  distribution: \"ubuntu\"\n  release: \"22.04\"\n  architecture: \"amd64\"")
	require.Contains(t, yaml, "source:\n  downloader: \"docker-http\"\n  url: \"ubuntu:22.04\"")
	require.Contains(t, yaml, "packages:\n  manager: \"apt\"")
	require.Contains(t, yaml, "path: \"/etc/nginx/nginx.conf\"")
	require.Contains(t, yaml, "user www-data;")
	require.Contains(t, yaml, "path: \"/var/www/html/index.html\"")
	require.Contains(t, yaml, "<h1>Success!</h1>")
	require.Contains(t, yaml, "path: \"/usr/local/bin/docker-entrypoint\"")
	require.Contains(t, yaml, "mode: \"0755\"")
	require.Contains(t, yaml, "exec /docker-entrypoint.sh nginx -g 'daemon off;'")
	require.Contains(t, yaml, "  - trigger: post-unpack")
	require.Contains(t, yaml, "apt-get update && apt-get install -y nginx && rm -rf /var/lib/apt/lists/*")
	require.Contains(t, yaml, "# EXPOSE 80:")
	require.NotContains(t, yaml, "post_files")
	require.NotContains(t, yaml, "post_scripts")
	require.NotContains(t, yaml, "targets:\n  lxd:")
}
