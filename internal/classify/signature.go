package classify

import (
	_ "embed"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"

	"github.com/Khaymah/vpswatch/internal/model"
)

//go:embed signatures.yaml
var defaultSignatures []byte

type Signature struct {
	Kind    model.Kind `yaml:"kind"`
	Unit    []string   `yaml:"unit"`
	Exe     []string   `yaml:"exe"`
	Comm    []string   `yaml:"comm"`
	Cmdline []string   `yaml:"cmdline"`
}

type signatureFile struct {
	Signatures []Signature `yaml:"signatures"`
}

func ParseSignatures(b []byte) ([]Signature, error) {
	var f signatureFile
	if err := yaml.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("classify: parse signatures: %w", err)
	}
	for i, s := range f.Signatures {
		if s.Kind == "" {
			return nil, fmt.Errorf("classify: signature %d has no kind", i)
		}
		if len(s.Unit)+len(s.Exe)+len(s.Comm)+len(s.Cmdline) == 0 {
			return nil, fmt.Errorf("classify: signature %q has no patterns", s.Kind)
		}
	}
	return f.Signatures, nil
}

func DefaultSignatures() []Signature {
	s, err := ParseSignatures(defaultSignatures)
	if err != nil {
		panic(err)
	}
	return s
}

func LoadSignatures(path string) ([]Signature, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("classify: read %s: %w", path, err)
	}
	extra, err := ParseSignatures(b)
	if err != nil {
		return nil, err
	}
	return append(extra, DefaultSignatures()...), nil
}
