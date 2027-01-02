package repository

import (
	"slices"
	"testing"

	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

// makeRes builds a ReservedItem with an optional menuId.
func makeRes(menuID *string, name string, price int) model.ReservedItem {
	return model.ReservedItem{MenuID: menuID, Name: name, Price: price}
}

// makeRec builds a TreatmentRecordItem with an optional menuId.
func makeRec(menuID *string, name string, price int) model.TreatmentRecordItem {
	return model.TreatmentRecordItem{MenuID: menuID, Name: name, Price: price}
}

func mID(s string) *string { return &s }

func TestCompareItems(t *testing.T) {
	cases := []struct {
		name        string
		reserved    []model.ReservedItem
		recorded    []model.TreatmentRecordItem
		wantAdded   bool
		wantChanged bool
	}{
		{
			name:     "A → A: どちらもfalse",
			reserved: []model.ReservedItem{makeRes(mID("a"), "A", 5500)},
			recorded: []model.TreatmentRecordItem{makeRec(mID("a"), "A", 5500)},
		},
		{
			name:      "A → A B: 追加",
			reserved:  []model.ReservedItem{makeRes(mID("a"), "A", 5500)},
			recorded:  []model.TreatmentRecordItem{makeRec(mID("a"), "A", 5500), makeRec(mID("b"), "B", 2200)},
			wantAdded: true,
		},
		{
			name:        "A → B: 変更",
			reserved:    []model.ReservedItem{makeRes(mID("a"), "A", 5500)},
			recorded:    []model.TreatmentRecordItem{makeRec(mID("b"), "B", 2200)},
			wantChanged: true,
		},
		{
			name:        "A B → A: 変更",
			reserved:    []model.ReservedItem{makeRes(mID("a"), "A", 5500), makeRes(mID("b"), "B", 2200)},
			recorded:    []model.TreatmentRecordItem{makeRec(mID("a"), "A", 5500)},
			wantChanged: true,
		},
		{
			name:        "A → B C: 追加と変更",
			reserved:    []model.ReservedItem{makeRes(mID("a"), "A", 5500)},
			recorded:    []model.TreatmentRecordItem{makeRec(mID("b"), "B", 2200), makeRec(mID("c"), "C", 1100)},
			wantAdded:   true,
			wantChanged: true,
		},
		{
			name:        "A 5500円 → A 5000円: 変更",
			reserved:    []model.ReservedItem{makeRes(mID("a"), "A", 5500)},
			recorded:    []model.TreatmentRecordItem{makeRec(mID("a"), "A", 5000)},
			wantChanged: true,
		},
		{
			name:        "A A → A: 変更",
			reserved:    []model.ReservedItem{makeRes(mID("a"), "A", 5500), makeRes(mID("a"), "A", 5500)},
			recorded:    []model.TreatmentRecordItem{makeRec(mID("a"), "A", 5500)},
			wantChanged: true,
		},
		{
			name:        "A → なし: 変更",
			reserved:    []model.ReservedItem{makeRes(mID("a"), "A", 5500)},
			recorded:    []model.TreatmentRecordItem{},
			wantChanged: true,
		},
		{
			name:     "A B → B A: どちらもfalse（順番を変えても同じ）",
			reserved: []model.ReservedItem{makeRes(mID("a"), "A", 5500), makeRes(mID("b"), "B", 2200)},
			recorded: []model.TreatmentRecordItem{makeRec(mID("b"), "B", 2200), makeRec(mID("a"), "A", 5500)},
		},
		{
			name:      "A 5500円 → A 5500円 A 5000円: 追加",
			reserved:  []model.ReservedItem{makeRes(mID("a"), "A", 5500)},
			recorded:  []model.TreatmentRecordItem{makeRec(mID("a"), "A", 5500), makeRec(mID("a"), "A", 5000)},
			wantAdded: true,
		},
		{
			name:      "A 5500円 → A 5000円 A 5500円: 追加",
			reserved:  []model.ReservedItem{makeRes(mID("a"), "A", 5500)},
			recorded:  []model.TreatmentRecordItem{makeRec(mID("a"), "A", 5000), makeRec(mID("a"), "A", 5500)},
			wantAdded: true,
		},
		{
			name:        "「その他」menuIdなし 5500円 → 同じ名前で5000円: 変更",
			reserved:    []model.ReservedItem{makeRes(nil, "その他", 5500)},
			recorded:    []model.TreatmentRecordItem{makeRec(nil, "その他", 5000)},
			wantChanged: true,
		},
		{
			name:      "menuIdなし 5500円 → 5500円 5000円: 追加",
			reserved:  []model.ReservedItem{makeRes(nil, "その他", 5500)},
			recorded:  []model.TreatmentRecordItem{makeRec(nil, "その他", 5500), makeRec(nil, "その他", 5000)},
			wantAdded: true,
		},
		{
			name:      "menuIdなしとあり: 同じ名前と料金なら同じ",
			reserved:  []model.ReservedItem{makeRes(nil, "A", 5500), makeRes(mID("b"), "B", 2200)},
			recorded:  []model.TreatmentRecordItem{makeRec(mID("a"), "A", 5500), makeRec(nil, "B", 2200), makeRec(nil, "A", 5000)},
			wantAdded: true,
		},
		{
			name:        "名前だけ変えた: 変更",
			reserved:    []model.ReservedItem{makeRes(mID("a"), "A", 5500)},
			recorded:    []model.TreatmentRecordItem{makeRec(mID("a"), "A2", 5500)},
			wantChanged: true,
		},
		{
			name:     "空の予約、空の記録: どちらもfalse",
			reserved: []model.ReservedItem{},
			recorded: []model.TreatmentRecordItem{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// The result is the same in any order
			reserved, recorded := slices.Clone(tc.reserved), slices.Clone(tc.recorded)
			for i := range 4 {
				gotAdded, gotChanged := compareItems(reserved, recorded)
				if gotAdded != tc.wantAdded || gotChanged != tc.wantChanged {
					t.Errorf("order %d: got %v/%v, want %v/%v", i, gotAdded, gotChanged, tc.wantAdded, tc.wantChanged)
				}
				slices.Reverse(recorded)
				if i == 1 {
					slices.Reverse(reserved)
				}
			}
		})
	}
}
