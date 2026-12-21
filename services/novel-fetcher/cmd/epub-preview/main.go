// Command epub-preview reports local EPUB metadata without printing the body.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"narou-viewer/services/novel-fetcher/internal/epub"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: epub-preview book.epub")
		os.Exit(2)
	}
	if err := preview(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func preview(name string) error {
	file, err := os.Open(name)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	book, err := epub.Preview(file, info.Size())
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(book)
}
