// Package episodeorder keeps episode identity separate from its position in a work.
package episodeorder

import (
	"cmp"
	"errors"
	"math/big"
	"strings"
)

// Order maps exact episode IDs to their one-based positions. A nil Order is
// reserved for callers with no TOC (legacy, offline data helpers).
type Order map[string]int

var ErrBoundary = errors.New("目次で抽出対象の話を確認できません。")
var ErrChanged = errors.New("保存済みの抽出範囲と現在の目次順が一致しません。抽出データを確認し、必要ならクリアしてから再生成してください。")

func FromIDs(ids []string) Order {
	if ids == nil {
		return nil
	}
	order := make(Order, len(ids))
	for i, id := range ids {
		if id != "" {
			order[id] = i + 1
		}
	}
	return order
}

func First(orders []Order) Order {
	if len(orders) == 0 {
		return nil
	}
	return orders[0]
}

func Numeric(left, right string) int {
	var a, b big.Int
	if _, ok := a.SetString(left, 10); ok {
		if _, ok := b.SetString(right, 10); ok {
			return a.Cmp(&b)
		}
	}
	return strings.Compare(left, right)
}

func (o Order) Compare(left, right string) int {
	if o == nil {
		return Numeric(left, right)
	}
	return cmp.Compare(o[left], o[right])
}

func (o Order) Contains(id string) bool {
	return id != "" && (o == nil || o[id] > 0)
}

func (o Order) Within(id, boundary string) bool {
	return o.Contains(id) && o.Contains(boundary) && o.Compare(id, boundary) <= 0
}

func (o Order) Before(id, boundary string) bool {
	return o.Contains(id) && o.Contains(boundary) && o.Compare(id, boundary) < 0
}

func (o Order) Previous(id string) string {
	position := o[id]
	if position > 1 {
		for candidate, rank := range o {
			if rank == position-1 {
				return candidate
			}
		}
	}
	return ""
}

func (o Order) Through(boundary string) []string {
	ids := make([]string, o[boundary])
	for id, position := range o {
		if position > 0 && position <= len(ids) {
			ids[position-1] = id
		}
	}
	return ids
}

func (o Order) IsNumericThrough(boundary string) bool {
	ids := o.Through(boundary)
	for i := 1; i < len(ids); i++ {
		if Numeric(ids[i-1], ids[i]) >= 0 {
			return false
		}
	}
	return true
}
