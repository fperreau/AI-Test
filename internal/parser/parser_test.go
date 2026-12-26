package parser

import (
	"reflect"
	"testing"
)

func TestParseDockerfile(t *testing.T) {
	content := "from ubuntu:22.04\n\nentrypoint [\"/init\"]\n"

	got, err := ParseDockerfile(content)
	if err != nil {
		t.Fatalf("ParseDockerfile() error = %v", err)
	}

	want := &Dockerfile{Instructions: []Instruction{
		{Type: "FROM", Content: "from ubuntu:22.04", Line: 1},
		{Type: "ENTRYPOINT", Content: "entrypoint [\"/init\"]", Line: 3},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseDockerfile() = %#v, want %#v", got, want)
	}
}
