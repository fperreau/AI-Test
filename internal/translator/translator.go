package translator

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/fperreau/AI-Test/internal/parser"
)

type YAMLIntermediate struct {
	Scripts     []string
	Files       map[string]string
	PostScripts []string
}

func TranslateDockerfile(dockerfile *parser.Dockerfile) (*YAMLIntermediate, error) {
	yaml := &YAMLIntermediate{
		Files: make(map[string]string),
	}

	for _, instruction := range dockerfile.Instructions {
		switch instruction.Type {
		case "FROM":
			continue
		case "RUN":
			script, err := translateRun(instruction)
			if err != nil {
				return nil, err
			}
			yaml.Scripts = append(yaml.Scripts, script)
		case "COPY":
			err := translateCopy(instruction, dockerfile.SourceDir, yaml)
			if err != nil {
				return nil, err
			}
		case "EXPOSE":
			script := translateExpose(instruction)
			yaml.PostScripts = append(yaml.PostScripts, script)
		case "CMD":
			script := translateCMD(instruction)
			yaml.PostScripts = append(yaml.PostScripts, script)
		default:
			// Handle unsupported instructions
			yaml.Scripts = append(yaml.Scripts, fmt.Sprintf("# Unsupported instruction: %s", instruction.Type))
		}
	}

	return yaml, nil
}

func translateRun(instruction parser.Instruction) (string, error) {
	cmd := instructionArguments(instruction.Content)
	if cmd == "" {
		return "", fmt.Errorf("invalid RUN instruction: %s", instruction.Content)
	}

	return strings.Join(strings.Fields(cmd), " "), nil
}

func translateCopy(instruction parser.Instruction, sourceDir string, yaml *YAMLIntermediate) error {
	parts, err := copyArguments(instruction.Content)
	if err != nil {
		return err
	}
	if len(parts) < 2 {
		return fmt.Errorf("invalid COPY instruction: %s", instruction.Content)
	}

	dest := parts[len(parts)-1]
	for _, src := range parts[:len(parts)-1] {
		sourcePath := src
		if !filepath.IsAbs(sourcePath) {
			sourcePath = filepath.Join(sourceDir, sourcePath)
		}

		info, err := os.Stat(sourcePath)
		if err != nil {
			return fmt.Errorf("invalid COPY source %s: %w", src, err)
		}

		if !info.IsDir() {
			content, err := os.ReadFile(sourcePath)
			if err != nil {
				return fmt.Errorf("invalid COPY source %s: %w", src, err)
			}
			destination := dest
			if strings.HasSuffix(dest, "/") {
				destination = filepath.Join(dest, filepath.Base(sourcePath))
			}
			yaml.Files[filepath.ToSlash(destination)] = string(content)
			continue
		}

		err = filepath.WalkDir(sourcePath, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}

			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			relativePath, err := filepath.Rel(sourcePath, path)
			if err != nil {
				return err
			}
			destination := filepath.Join(dest, relativePath)
			yaml.Files[filepath.ToSlash(destination)] = string(content)
			return nil
		})
		if err != nil {
			return fmt.Errorf("invalid COPY source %s: %w", src, err)
		}
	}

	return nil
}

func instructionArguments(content string) string {
	content = strings.TrimSpace(content)
	if index := strings.IndexFunc(content, unicode.IsSpace); index >= 0 {
		return strings.TrimSpace(content[index:])
	}
	return ""
}

func copyArguments(content string) ([]string, error) {
	args := instructionArguments(content)
	if strings.HasPrefix(args, "[") {
		var parts []string
		if err := json.Unmarshal([]byte(args), &parts); err != nil {
			return nil, fmt.Errorf("invalid COPY instruction: %s", content)
		}
		return parts, nil
	}
	return strings.Fields(args), nil
}

func translateExpose(instruction parser.Instruction) string {
	parts := strings.Fields(instructionArguments(instruction.Content))
	if len(parts) == 0 {
		return fmt.Sprintf("# Invalid EXPOSE instruction: %s", instruction.Content)
	}

	port := parts[0]

	// Generate the post-script to configure the port
	return fmt.Sprintf(`#!/bin/sh
incus config device add ${CONTAINER_NAME} nginx-port proxy listen=tcp:0.0.0.0:%s connect=tcp:127.0.0.1:%s`, port, port)
}

func translateCMD(instruction parser.Instruction) string {
	args := instructionArguments(instruction.Content)
	if args == "" {
		return fmt.Sprintf("# Invalid CMD instruction: %s", instruction.Content)
	}

	if strings.HasPrefix(args, "[") {
		var command []string
		if err := json.Unmarshal([]byte(args), &command); err != nil || len(command) == 0 {
			return fmt.Sprintf("# Invalid CMD instruction: %s", instruction.Content)
		}
		args = strings.Join(command, " ")
	}

	// Generate the post-script to start the service
	return fmt.Sprintf(`#!/bin/sh
incus exec ${CONTAINER_NAME} -- %s`, args)
}
