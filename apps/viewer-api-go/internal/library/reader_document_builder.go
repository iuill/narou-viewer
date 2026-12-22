package library

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
)

// IllustrationParagraphs defines the zero-based coordinate system for afterBlock.
// Front matter, section separators and images are not paragraph positions.
func IllustrationParagraphs(doc ReaderDocument) []ReaderBlock {
	var paragraphs []ReaderBlock
	for _, block := range doc.Blocks {
		if block.Section == "body" && block.Type == "paragraph" {
			paragraphs = append(paragraphs, block)
		}
	}
	return paragraphs
}

func IllustrationContentETag(paragraphs []ReaderBlock) string {
	hash := sha256.New()
	if err := json.NewEncoder(hash).Encode(paragraphs); err != nil {
		return ""
	}
	return fmt.Sprintf("paragraphs-v1:%x", hash.Sum(nil))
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
