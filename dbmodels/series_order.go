package dbmodels

import (
	"slices"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type SeriesEntrySortKey struct {
	EntryID        string
	Year           int
	PreferredTitle string
	MusenalmID     int
}

func NormalizeSeriesEntryOrder(ids []string, allowed map[string]struct{}) []string {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(ids))
	normalized := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if allowed != nil {
			if _, ok := allowed[id]; !ok {
				continue
			}
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		normalized = append(normalized, id)
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}

func CompareSeriesEntryChronological(left, right SeriesEntrySortKey, collator *collate.Collator) int {
	if left.Year != right.Year {
		return left.Year - right.Year
	}
	if left.PreferredTitle != right.PreferredTitle {
		if collator != nil {
			if cmp := collator.CompareString(left.PreferredTitle, right.PreferredTitle); cmp != 0 {
				return cmp
			}
		} else if left.PreferredTitle < right.PreferredTitle {
			return -1
		} else {
			return 1
		}
	}
	if left.MusenalmID != right.MusenalmID {
		return left.MusenalmID - right.MusenalmID
	}
	return strings.Compare(left.EntryID, right.EntryID)
}

// SortSeriesItems orders items belonging to a series.
//
// When entryOrder is empty, items are sorted chronologically (Year ASC with
// Year == 0 first, then German-collated PreferredTitle ASC, then MusenalmID ASC).
//
// When entryOrder is non-empty, items present in entryOrder keep their explicit
// relative order while unranked items (e.g. newly added entries) are slotted in
// where they fit by year (undated items with Year <= 0 at the start; dated items
// right after the last item with 0 < Year <= item.Year, or right after leading
// undated items if earlier than all dated items).
func SortSeriesItems[T any](items []T, entryOrder []string, keyFn func(T) SeriesEntrySortKey) {
	if len(items) <= 1 {
		return
	}

	collator := collate.New(language.German)
	rank := make(map[string]int, len(entryOrder))
	for _, raw := range entryOrder {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, exists := rank[id]; !exists {
			rank[id] = len(rank)
		}
	}

	if len(rank) == 0 {
		slices.SortFunc(items, func(a, b T) int {
			return CompareSeriesEntryChronological(keyFn(a), keyFn(b), collator)
		})
		return
	}

	pinned := make([]T, 0, len(items))
	unpinned := make([]T, 0)
	for _, item := range items {
		k := keyFn(item)
		if _, ok := rank[k.EntryID]; ok {
			pinned = append(pinned, item)
		} else {
			unpinned = append(unpinned, item)
		}
	}

	slices.SortFunc(pinned, func(a, b T) int {
		ka := keyFn(a)
		kb := keyFn(b)
		if ra, rb := rank[ka.EntryID], rank[kb.EntryID]; ra != rb {
			return ra - rb
		}
		return CompareSeriesEntryChronological(ka, kb, collator)
	})

	if len(unpinned) == 0 {
		copy(items, pinned)
		return
	}

	slices.SortFunc(unpinned, func(a, b T) int {
		return CompareSeriesEntryChronological(keyFn(a), keyFn(b), collator)
	})

	result := make([]T, 0, len(items))
	result = append(result, pinned...)

	for _, u := range unpinned {
		uKey := keyFn(u)
		insertAt := 0
		if uKey.Year <= 0 {
			for insertAt < len(result) {
				rKey := keyFn(result[insertAt])
				if rKey.Year > 0 {
					break
				}
				if CompareSeriesEntryChronological(rKey, uKey, collator) > 0 {
					break
				}
				insertAt++
			}
		} else {
			lastLE := -1
			leadingUndated := 0
			countingLeading := true
			for idx, existing := range result {
				rKey := keyFn(existing)
				if countingLeading {
					if rKey.Year <= 0 {
						leadingUndated = idx + 1
					} else {
						countingLeading = false
					}
				}
				if rKey.Year > 0 && rKey.Year <= uKey.Year {
					lastLE = idx
				}
			}
			if lastLE >= 0 {
				insertAt = lastLE + 1
			} else {
				insertAt = leadingUndated
			}
		}

		result = slices.Insert(result, insertAt, u)
	}

	copy(items, result)
}

func SortEntriesForSeries(entries []*Entry, entryOrder []string) {
	SortSeriesItems(entries, entryOrder, func(e *Entry) SeriesEntrySortKey {
		if e == nil {
			return SeriesEntrySortKey{}
		}
		return SeriesEntrySortKey{
			EntryID:        e.Id,
			Year:           e.Year(),
			PreferredTitle: e.PreferredTitle(),
			MusenalmID:     e.MusenalmID(),
		}
	})
}
