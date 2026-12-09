// Manual ordering keeps the operator's first eligible account first.
package account

import "sort"

// ManualOrderStrategy follows saved account positions, then insertion order.
type ManualOrderStrategy struct{}

// Select chooses the first eligible account without rotating or consulting quota.
func (*ManualOrderStrategy) Select(candidates []PoolEntry, _ Selection) (PoolEntry, error) {
	if len(candidates) == 0 {
		return PoolEntry{}, ErrNoCredentials
	}
	best := candidates[0]
	for _, candidate := range candidates[1:] {
		if manualOrderLess(candidate, best) {
			best = candidate
		}
	}
	return best, nil
}

// SortManualOrder orders account views the same way manual selection does.
func SortManualOrder(entries []PoolEntry) {
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].ProviderID != entries[j].ProviderID {
			return entries[i].ProviderID < entries[j].ProviderID
		}
		return manualOrderLess(entries[i], entries[j])
	})
}

func manualOrderLess(left, right PoolEntry) bool {
	if left.OrderPosition != right.OrderPosition {
		if left.OrderPosition == 0 {
			return false
		}
		if right.OrderPosition == 0 {
			return true
		}
		return left.OrderPosition < right.OrderPosition
	}
	return left.InsertionOrder < right.InsertionOrder
}

// ApplyManualOrder updates positions and strategy together without evicting conversation pins.
func (p *Pool) ApplyManualOrder(ids []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	positions := make(map[string]int, len(ids))
	for index, id := range ids {
		positions[id] = index + 1
	}
	for index := range p.entries {
		p.entries[index].OrderPosition = positions[p.entries[index].ID]
	}
	p.strategy = &ManualOrderStrategy{}
}
