package optimizer

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/fperreau/AI-Test/internal/translator"
)

type outputFile struct {
	path    string
	content string
	mode    string
}

func OptimizeYAML(yamlIntermediate *translator.YAMLIntermediate) (string, error) {
	if yamlIntermediate == nil {
		return "", fmt.Errorf("YAML intermediate is nil")
	}

	image := yamlIntermediate.Image
	if image.Distribution == "" {
		image.Distribution = "ubuntu"
	}
	if image.Release == "" {
		image.Release = "jammy"
	}
	if image.Architecture == "" {
		image.Architecture = "amd64"
	}
	source := yamlIntermediate.Source
	if source.Downloader == "" {
		source.Downloader = "docker-http"
	}
	if source.URL == "" {
		source.URL = "ubuntu:jammy"
	}
	manager := yamlIntermediate.PackageManager
	if manager == "" {
		manager = "apt"
	}

	var yamlBuilder strings.Builder
	yamlBuilder.WriteString("image:\n")
	writeScalar(&yamlBuilder, "  ", "distribution", image.Distribution)
	writeScalar(&yamlBuilder, "  ", "release", image.Release)
	writeScalar(&yamlBuilder, "  ", "architecture", image.Architecture)
	yamlBuilder.WriteString("source:\n")
	writeScalar(&yamlBuilder, "  ", "downloader", source.Downloader)
	writeScalar(&yamlBuilder, "  ", "url", source.URL)
	yamlBuilder.WriteString("packages:\n")
	writeScalar(&yamlBuilder, "  ", "manager", manager)
	yamlBuilder.WriteString("targets:\n")
	yamlBuilder.WriteString("  incus: {}\n")

	files := make(map[string]outputFile, len(yamlIntermediate.Files)+1)
	for path, content := range yamlIntermediate.Files {
		files[path] = outputFile{path: path, content: content}
	}
	if startupScript := yamlIntermediate.StartupScript(); startupScript != "" {
		files[translator.EntrypointPath] = outputFile{
			path:    translator.EntrypointPath,
			content: startupScript,
			mode:    "0755",
		}
	}
	if len(files) > 0 {
		yamlBuilder.WriteString("files:\n")
		paths := make([]string, 0, len(files))
		for path := range files {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		for _, path := range paths {
			writeFile(&yamlBuilder, files[path])
		}
	}

	mergedScripts := mergeScripts(yamlIntermediate.Scripts)
	if len(mergedScripts) > 0 {
		yamlBuilder.WriteString("actions:\n")
		yamlBuilder.WriteString("  - trigger: post-unpack\n")
		yamlBuilder.WriteString("    action: |\n")
		script := "#!/bin/sh\nset -e\n" + strings.Join(mergedScripts, "\n") + "\n"
		writeBlock(&yamlBuilder, script, "      ")
	}

	for _, warning := range yamlIntermediate.Warnings {
		writeComment(&yamlBuilder, warning)
	}
	for _, port := range yamlIntermediate.ExposedPorts {
		writeComment(&yamlBuilder, fmt.Sprintf("EXPOSE %s: configure the corresponding Incus device on the instance", port))
	}

	return yamlBuilder.String(), nil
}

func writeScalar(builder *strings.Builder, indent, key, value string) {
	fmt.Fprintf(builder, "%s%s: %s\n", indent, key, strconv.Quote(value))
}

func writeFile(builder *strings.Builder, file outputFile) {
	builder.WriteString("  - generator: dump\n")
	writeScalar(builder, "    ", "path", file.path)
	if file.mode != "" {
		writeScalar(builder, "    ", "mode", file.mode)
	}
	builder.WriteString("    content: |\n")
	writeBlock(builder, file.content, "      ")
}

func writeBlock(builder *strings.Builder, content, indent string) {
	content = strings.TrimSuffix(content, "\n")
	for _, line := range strings.Split(content, "\n") {
		builder.WriteString(indent)
		builder.WriteString(line)
		builder.WriteString("\n")
	}
}

func writeComment(builder *strings.Builder, comment string) {
	for _, line := range strings.Split(comment, "\n") {
		builder.WriteString("# ")
		builder.WriteString(line)
		builder.WriteString("\n")
	}
}

func mergeScripts(scripts []string) []string {
	var merged []string
	var currentScript strings.Builder

	for _, script := range scripts {
		if currentScript.Len() > 0 {
			currentScript.WriteString(" && ")
		}
		currentScript.WriteString(script)
	}

	if currentScript.Len() > 0 {
		merged = append(merged, currentScript.String())
	}

	return merged
}
