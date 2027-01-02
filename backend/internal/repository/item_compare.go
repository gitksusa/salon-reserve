package repository

import (
	"slices"

	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

// compareItems tells how the items of a record differ from those of its reservation.
// isAdded: there are more of them. isChanged: something that was reserved is not there
// any more with the same name and price. The order of the items does not matter.
func compareItems(reserved []model.ReservedItem, recorded []model.TreatmentRecordItem) (isAdded, isChanged bool) {
	isAdded = len(recorded) > len(reserved)

	recorded = slices.Clone(recorded)
	// Every recorded item is used once. The same menu goes first: an item that was typed
	// in has no menu, and is compared only by its name.
	for _, isSameMenu := range []func(a, b *string) bool{
		func(a, b *string) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b },
		func(a, b *string) bool { return a == nil || b == nil },
	} {
		missing := []model.ReservedItem{}
		for _, r := range reserved {
			i := slices.IndexFunc(recorded, func(t model.TreatmentRecordItem) bool {
				return isSameMenu(r.MenuID, t.MenuID) && r.Name == t.Name && r.Price == t.Price
			})
			if i < 0 {
				missing = append(missing, r)
				continue
			}
			recorded = slices.Delete(recorded, i, i+1)
		}
		reserved = missing
	}
	return isAdded, len(reserved) > 0
}
