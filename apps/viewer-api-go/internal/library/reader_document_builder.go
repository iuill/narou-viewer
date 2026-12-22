package library

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
)

// IllustrationContentETag binds positions to uncorrected body blocks and
// their absolute indices. Fetch timestamps and postscripts do not affect them.
func IllustrationContentETag(doc ReaderDocument) string {
	hash := sha256.New()
	encoder := json.NewEncoder(hash)
	for index, block := range doc.Blocks {
		if block.Section != "body" {
			continue
		}
		if err := encoder.Encode(struct {
			Index int
			Block ReaderBlock
		}{index, block}); err != nil {
			return ""
		}
	}
	return fmt.Sprintf("body-v1:%x", hash.Sum(nil))
}

func readerDocument(chapter string, subchapter string, title string, sections map[string]string) ReaderDocument {
	blocks := []ReaderBlock{}
	if chapter != "" {
		blocks = append(blocks, ReaderBlock{Type: "meta", Role: "chapter", Text: chapter})
	}
	if subchapter != "" {
		blocks = append(blocks, ReaderBlock{Type: "meta", Role: "subchapter", Text: subchapter})
	}
	blocks = append(blocks, ReaderBlock{Type: "title", Text: title})
	hasPreviousSection := false
	for _, section := range []string{"introduction", "body", "postscript"} {
		sectionHTML := sections[section]
		if strings.TrimSpace(sectionHTML) == "" {
			continue
		}
		sectionBlocks := buildReaderSectionBlocks(sectionHTML, section)
		if len(sectionBlocks) == 0 {
			continue
		}
		if hasPreviousSection {
			blocks = append(blocks, readerSectionSeparatorBlock(section))
		}
		blocks = append(blocks, sectionBlocks...)
		hasPreviousSection = true
	}
	return ReaderDocument{Version: 1, Blocks: blocks}
}
