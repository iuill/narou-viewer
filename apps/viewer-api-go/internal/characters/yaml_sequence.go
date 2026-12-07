package characters

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"narou-viewer/apps/viewer-api-go/internal/state/schemaguard"

	"gopkg.in/yaml.v3"
)

// readCharacterSequence reads a guarded header followed by a character sequence,
// using either the current indentationless writer or the older yaml.Marshal
// indentation. Other layouts go through the ordinary whole-document decoder.
func readCharacterSequence[H, T any](path string, contract schemaguard.Contract, keepRecords bool, fallback func([]byte, schemaguard.Contract) (H, []T, schemaguard.Result, error)) (H, []T, bool, schemaguard.Result, error) {
	var header H
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return header, nil, false, schemaguard.Result{}, nil
	}
	if err != nil {
		return header, nil, false, schemaguard.Result{}, err
	}
	records, result, matched, err := decodeCharacterSequence[T](bufio.NewReader(file), contract.WithPath(path), keepRecords, &header)
	if err != nil || matched {
		_ = file.Close()
		return header, records, err == nil, result, err
	}
	// Rewind the same snapshot even if an atomic writer has replaced the path.
	defer file.Close()
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return header, nil, false, schemaguard.Result{}, err
	}
	raw, err := io.ReadAll(file)
	if err != nil {
		return header, nil, false, schemaguard.Result{}, err
	}
	header, records, result, err = fallback(raw, contract.WithPath(path))
	if !keepRecords {
		records = nil
	}
	return header, records, err == nil, result, err
}

func decodeCharacterSequence[T any](reader *bufio.Reader, contract schemaguard.Contract, keepRecords bool, header any) ([]T, schemaguard.Result, bool, error) {
	var none schemaguard.Result
	first, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, none, false, err
	}
	if first != fmt.Sprintf("schema_version: %d\n", contract.Current) {
		return nil, none, false, nil
	}
	var chunk bytes.Buffer
	chunk.WriteString(first)
	empty := false
	for {
		line, err := readCharacterLine(reader)
		if errors.Is(err, io.EOF) {
			return nil, none, false, nil
		}
		if err != nil {
			return nil, none, false, err
		}
		if bytes.Equal(line, []byte("characters:\n")) || bytes.Equal(line, []byte("characters: []\n")) {
			empty = len(line) != len("characters:\n")
			break
		}
		if !isCharacterHeaderLine(line) {
			return nil, none, false, nil
		}
		chunk.Write(line)
	}
	result, err := schemaguard.DecodeYAML(chunk.Bytes(), contract, header)
	if err != nil {
		return nil, none, false, nil
	}
	chunk.Reset()
	records := []T{}
	sequenceIndent := -1
	readRecord := func() bool {
		var record []T
		if err := yaml.Unmarshal(chunk.Bytes(), &record); err != nil || len(record) != 1 {
			return false
		}
		if keepRecords {
			records = append(records, record[0])
		}
		chunk.Reset()
		return true
	}
	for {
		line, err := readCharacterLine(reader)
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, none, false, err
		}
		if len(line) != 0 {
			content := bytes.TrimLeft(line, " ")
			indent := len(line) - len(content)
			startsRecord := bytes.HasPrefix(content, []byte("- character_id: "))
			switch {
			case empty:
				return nil, none, false, nil
			case sequenceIndent < 0 && startsRecord && (indent == 0 || indent == 4):
				sequenceIndent = indent
			case startsRecord && indent == sequenceIndent:
				if chunk.Len() != 0 && !readRecord() {
					return nil, none, false, nil
				}
			case sequenceIndent < 0 || (indent <= sequenceIndent && len(bytes.TrimSpace(content)) != 0):
				return nil, none, false, nil
			}
			chunk.Write(line)
		}
		if errors.Is(err, io.EOF) {
			break
		}
	}
	if !empty && (chunk.Len() == 0 || !readRecord()) {
		return nil, none, false, nil
	}
	return records, result, true, nil
}

func isCharacterHeaderLine(line []byte) bool {
	if len(line) == 0 || line[0] == ' ' || line[0] == '\n' {
		return true
	}
	key, _, found := bytes.Cut(line, []byte(":"))
	if !found {
		return false
	}
	switch string(key) {
	case "schema_version", "novel_id", "processed_up_to_episode_index",
		"next_character_ordinal", "retired_character_ids", "identity_merge_events",
		"unresolved_mentions", "episode_etags":
		return true
	}
	// An alternate spelling of "characters", a merge key or another
	// non-canonical root field must not bypass whole-document validation.
	return false
}

func readCharacterLine(reader *bufio.Reader) ([]byte, error) {
	line, err := reader.ReadSlice('\n')
	if !errors.Is(err, bufio.ErrBufferFull) {
		return line, err
	}
	line = bytes.Clone(line)
	tail, err := reader.ReadBytes('\n')
	return append(line, tail...), err
}
