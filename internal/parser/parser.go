package parser

import (
	"strings"

	"github.com/moby/buildkit/frontend/dockerfile/parser"
)

type Dockerfile struct {
	Instructions []Instruction
	SourceDir    string
}

type Instruction struct {
	Type    string
	Content string
	Line    int
}

func ParseDockerfile(content string) (*Dockerfile, error) {
	result, err := parser.Parse(strings.NewReader(content))
	if err != nil {
		return nil, err
	}

	var instructions []Instruction
	for _, child := range result.AST.Children {
		instructions = append(instructions, Instruction{
			Type:    strings.ToUpper(child.Value),
			Content: child.Original,
			Line:    child.StartLine,
		})
	}

	return &Dockerfile{Instructions: instructions}, nil
}
