package yamlfile

import (
	"os"

	"gopkg.in/yaml.v3"
)

func Read(path string, target any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return yaml.Unmarshal(raw, target)
}
