package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/fperreau/AI-Test/internal/optimizer"
	"github.com/fperreau/AI-Test/internal/parser"
	"github.com/fperreau/AI-Test/internal/translator"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: AI-Test <dockerfile>")
		os.Exit(1)
	}

	dockerfilePath := os.Args[1]
	content, err := os.ReadFile(dockerfilePath)
	if err != nil {
		fmt.Printf("Error reading Dockerfile: %v\n", err)
		os.Exit(1)
	}

	dockerfile, err := parser.ParseDockerfile(string(content))
	if err != nil {
		fmt.Printf("Error parsing Dockerfile: %v\n", err)
		os.Exit(1)
	}
	dockerfile.SourceDir = filepath.Dir(dockerfilePath)

	yamlIntermediate, err := translator.TranslateDockerfile(dockerfile)
	if err != nil {
		fmt.Printf("Error translating Dockerfile: %v\n", err)
		os.Exit(1)
	}

	finalYAML, err := optimizer.OptimizeYAML(yamlIntermediate)
	if err != nil {
		fmt.Printf("Error optimizing YAML: %v\n", err)
		os.Exit(1)
	}

	fmt.Print(finalYAML)
}
