// Package listpage defines paging for reader lists, independent of storage.
package listpage

import "slices"

type Request struct {
	Offset     int
	Limit      int
	Categories []string
}

type Info struct {
	TotalCount    int `json:"totalCount"`
	FilteredCount int `json:"filteredCount"`
	Offset        int `json:"offset"`
	Limit         int `json:"limit"`
}

func (r Request) Includes(category string) bool {
	return len(r.Categories) == 0 || slices.Contains(r.Categories, category)
}

func (r Request) Window(total, filtered int) Info {
	limit := max(1, r.Limit)
	offset := min(max(0, r.Offset), max(0, filtered-1)/limit*limit)
	return Info{TotalCount: total, FilteredCount: filtered, Offset: offset, Limit: limit}
}

func (i Info) End() int { return min(i.FilteredCount, i.Offset+i.Limit) }
