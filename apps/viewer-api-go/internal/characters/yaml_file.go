package characters

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"narou-viewer/apps/viewer-api-go/internal/fsatomic"
	"narou-viewer/apps/viewer-api-go/internal/state/filequarantine"
	"narou-viewer/apps/viewer-api-go/internal/state/schemaguard"

	"gopkg.in/yaml.v3"
)

func readYAMLIfExists(path string, target any) (bool, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, yaml.Unmarshal(raw, target)
}

func readCharacterEventsIfExists(path string, target *characterEventsDocument) (bool, schemaguard.Result, error) {
	return readGuardedYAMLIfExists(path, CharacterEventsSchemaContract, target)
}

func readCharacterProfilesIfExists(path string, target *profilesDocument) (bool, schemaguard.Result, error) {
	return readGuardedYAMLIfExists(path, CharacterProfilesSchemaContract, target)
}

func readGuardedYAMLIfExists(path string, contract schemaguard.Contract, target any) (bool, schemaguard.Result, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, schemaguard.Result{}, nil
	}
	if err != nil {
		return false, schemaguard.Result{}, err
	}
	result, err := schemaguard.DecodeYAML(raw, contract.WithPath(path), target)
	return err == nil, result, err
}

func prepareCharacterProfileForWrite(path string) error {
	var doc profilesDocument
	_, _, err := readCharacterProfilesIfExists(path, &doc)
	if err == nil {
		return nil
	}
	if _, ok := schemaguard.AsGuardError(err); !ok {
		return err
	}
	_, err = filequarantine.Move(path, "unsupported")
	return err
}

func quarantineCharacterProfile(path string, err error) (bool, error) {
	if _, ok := schemaguard.AsGuardError(err); !ok {
		return false, err
	}
	_, moveErr := filequarantine.Move(path, "unsupported")
	return moveErr == nil, moveErr
}

func removeIfExists(path string) (bool, error) {
	if err := os.Remove(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// writeCharacterYAMLAtomic keeps the YAML emitter's working set to one
// character at a time. The record fragments form a single indentationless
// sequence under characters, in the same document as the header.
func writeCharacterYAMLAtomic[T any](path string, header any, records []T) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return fsatomic.Write(path, 0o644, func(w io.Writer) error {
		if err := writeYAMLFragment(w, header); err != nil {
			return err
		}
		if len(records) == 0 {
			_, err := io.WriteString(w, "characters: []\n")
			return err
		}
		if _, err := io.WriteString(w, "characters:\n"); err != nil {
			return err
		}
		for i := range records {
			if err := writeYAMLFragment(w, records[i:i+1]); err != nil {
				return err
			}
		}
		return nil
	})
}

func writeYAMLFragment(w io.Writer, value any) error {
	raw, err := marshalYAML(value)
	if err != nil {
		return err
	}
	// A trailing keep-chomp block scalar can emit a document end marker.
	// Remove only that marker, leaving the scalar's trailing line breaks.
	if bytes.HasSuffix(raw, []byte("\n...\n")) {
		raw = raw[:len(raw)-len("...\n")]
	}
	_, err = w.Write(raw)
	return err
}

func marshalYAML(value any) (raw []byte, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("marshal yaml: %v", recovered)
		}
	}()
	return yaml.Marshal(value)
}
