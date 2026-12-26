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

const EntrypointPath = "/usr/local/bin/docker-entrypoint"

type Image struct {
	Distribution string
	Release      string
	Architecture string
}

type Source struct {
	Downloader string
	URL        string
}

type Command struct {
	Args  []string
	Shell bool
}

type YAMLIntermediate struct {
	Image          Image
	Source         Source
	PackageManager string
	Scripts        []string
	Files          map[string]string
	Entrypoint     *Command
	CMD            *Command
	ExposedPorts   []string
	Warnings       []string
}

func TranslateDockerfile(dockerfile *parser.Dockerfile) (*YAMLIntermediate, error) {
	if dockerfile == nil {
		return nil, fmt.Errorf("dockerfile is nil")
	}

	yaml := &YAMLIntermediate{
		Files:          make(map[string]string),
		PackageManager: "apt",
	}
	foundFrom := false

	for _, instruction := range dockerfile.Instructions {
		switch instruction.Type {
		case "FROM":
			if foundFrom {
				return nil, fmt.Errorf("multiple FROM instructions are not supported")
			}
			image, source, manager, err := translateFrom(instruction)
			if err != nil {
				return nil, err
			}
			yaml.Image = image
			yaml.Source = source
			yaml.PackageManager = manager
			foundFrom = true
		case "RUN":
			script, err := translateRun(instruction)
			if err != nil {
				return nil, err
			}
			yaml.Scripts = append(yaml.Scripts, script)
		case "COPY":
			if err := translateCopy(instruction, dockerfile.SourceDir, yaml); err != nil {
				return nil, err
			}
		case "EXPOSE":
			ports, err := translateExpose(instruction)
			if err != nil {
				return nil, err
			}
			yaml.ExposedPorts = append(yaml.ExposedPorts, ports...)
		case "CMD":
			command, err := parseCommand(instruction)
			if err != nil {
				return nil, err
			}
			yaml.CMD = command
		case "ENTRYPOINT":
			command, err := parseCommand(instruction)
			if err != nil {
				return nil, err
			}
			yaml.Entrypoint = command
		default:
			yaml.Warnings = append(yaml.Warnings, fmt.Sprintf("Unsupported instruction: %s", instruction.Type))
		}
	}

	if !foundFrom {
		return nil, fmt.Errorf("missing FROM instruction")
	}

	return yaml, nil
}

func translateFrom(instruction parser.Instruction) (Image, Source, string, error) {
	fields := strings.Fields(instructionArguments(instruction.Content))
	if len(fields) == 0 {
		return Image{}, Source{}, "", fmt.Errorf("invalid FROM instruction: %s", instruction.Content)
	}

	architecture := "amd64"
	reference := ""
	for _, field := range fields {
		if strings.HasPrefix(field, "--platform=") {
			platform := strings.TrimPrefix(field, "--platform=")
			if !strings.Contains(platform, "$") {
				parts := strings.Split(platform, "/")
				if len(parts) > 0 && parts[len(parts)-1] != "" {
					architecture = parts[len(parts)-1]
				}
			}
			continue
		}
		if strings.HasPrefix(field, "--") {
			continue
		}
		reference = field
		break
	}

	if reference == "" {
		return Image{}, Source{}, "", fmt.Errorf("invalid FROM instruction: %s", instruction.Content)
	}
	if reference == "scratch" {
		return Image{}, Source{}, "", fmt.Errorf("FROM scratch is not supported")
	}

	name := reference
	if digest := strings.Index(name, "@"); digest >= 0 {
		name = name[:digest]
	}
	tag := "latest"
	lastSlash := strings.LastIndex(name, "/")
	if colon := strings.LastIndex(name, ":"); colon > lastSlash {
		tag = name[colon+1:]
		name = name[:colon]
	}
	if name == "" || tag == "" {
		return Image{}, Source{}, "", fmt.Errorf("invalid FROM instruction: %s", instruction.Content)
	}

	distribution := name
	if slash := strings.LastIndex(distribution, "/"); slash >= 0 {
		distribution = distribution[slash+1:]
	}
	if distribution == "" {
		return Image{}, Source{}, "", fmt.Errorf("invalid FROM instruction: %s", instruction.Content)
	}

	image := Image{
		Distribution: distribution,
		Release:      tag,
		Architecture: architecture,
	}
	source := Source{Downloader: "docker-http", URL: reference}
	return image, source, packageManager(distribution), nil
}

func packageManager(distribution string) string {
	switch strings.ToLower(distribution) {
	case "alpine":
		return "apk"
	case "centos", "fedora", "rhel", "rocky", "rockylinux", "almalinux":
		return "dnf"
	case "arch", "archlinux":
		return "pacman"
	case "opensuse", "opensuse-leap", "opensuse-tumbleweed":
		return "zypper"
	default:
		return "apt"
	}
}

func translateRun(instruction parser.Instruction) (string, error) {
	cmd := instructionArguments(instruction.Content)
	if cmd == "" {
		return "", fmt.Errorf("invalid RUN instruction: %s", instruction.Content)
	}

	if strings.HasPrefix(cmd, "[") {
		var args []string
		if err := json.Unmarshal([]byte(cmd), &args); err == nil && len(args) > 0 {
			return joinShellArgs(args), nil
		}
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

func parseCommand(instruction parser.Instruction) (*Command, error) {
	args := instructionArguments(instruction.Content)
	if args == "" {
		return nil, fmt.Errorf("invalid %s instruction: %s", instruction.Type, instruction.Content)
	}

	if strings.HasPrefix(args, "[") {
		var argv []string
		if err := json.Unmarshal([]byte(args), &argv); err != nil {
			return nil, fmt.Errorf("invalid %s instruction: %s", instruction.Type, instruction.Content)
		}
		if len(argv) == 0 {
			return nil, fmt.Errorf("invalid %s instruction: %s", instruction.Type, instruction.Content)
		}
		return &Command{Args: argv}, nil
	}

	return &Command{Args: []string{args}, Shell: true}, nil
}

func translateExpose(instruction parser.Instruction) ([]string, error) {
	ports := strings.Fields(instructionArguments(instruction.Content))
	if len(ports) == 0 {
		return nil, fmt.Errorf("invalid EXPOSE instruction: %s", instruction.Content)
	}
	return ports, nil
}

func (y *YAMLIntermediate) StartupScript() string {
	if y == nil {
		return ""
	}

	var args []string
	switch {
	case y.Entrypoint != nil:
		args = y.Entrypoint.argv()
		if !y.Entrypoint.Shell && y.CMD != nil {
			args = append(args, y.CMD.argv()...)
		}
	case y.CMD != nil:
		args = y.CMD.argv()
	default:
		return ""
	}

	if len(args) == 0 {
		return ""
	}
	return "#!/bin/sh\nexec " + joinShellArgs(args) + "\n"
}

func (c Command) argv() []string {
	if c.Shell && len(c.Args) > 0 {
		return []string{"/bin/sh", "-c", c.Args[0]}
	}
	return append([]string(nil), c.Args...)
}

func joinShellArgs(args []string) string {
	quoted := make([]string, len(args))
	for i, arg := range args {
		quoted[i] = shellQuote(arg)
	}
	return strings.Join(quoted, " ")
}

func shellQuote(value string) string {
	if value == "" {
		return "''"
	}

	safe := true
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_@%+=:,./-", r) {
			continue
		}
		safe = false
		break
	}
	if safe {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}
