package handler_test

import (
	"bytes"
	"encoding/json"
	"log"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

// updateRecord sends body as someone who has just opened the record. Give
// "updatedAt" in body to send something else.
func (e *adminResvEnv) updateRecord(t *testing.T, r *gin.Engine, recordID string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	sent := map[string]any{"updatedAt": e.recordUpdatedAt(t, recordID), "counselingNote": ""}
	maps.Copy(sent, body)
	return doMenuRequest(t, r, http.MethodPut, "/api/admin/tenants/shop/treatment-records/"+recordID, e.token, sent)
}

func (e *adminResvEnv) recordUpdatedAt(t *testing.T, recordID string) string {
	t.Helper()
	var at time.Time
	require.NoError(t, e.db.QueryRow(`SELECT updated_at FROM treatment_records WHERE id = $1`, recordID).Scan(&at))
	return at.UTC().Format("2006-01-02T15:04:05.000000Z")
}

func decodeTreatmentRecord(t *testing.T, w *httptest.ResponseRecorder) model.TreatmentRecord {
	t.Helper()
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var resp struct {
		Record model.TreatmentRecord `json:"record"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	return resp.Record
}

// ---------- test 8: 全項目の保存 ----------

func TestTreatmentRecord_UpdateAllFields(t *testing.T) {
	e := newAdminResvEnv(t)

	resvID := e.book(t, jan(8, 10, 0))
	e.exec(t, `UPDATE reservations SET request_note = 'ご要望', total_price = 9900 WHERE id = $1`, resvID)
	e.addItem(t, resvID, "もとのメニュー", 9900, 60, jan(1, 0, 0))
	r8 := e.router(jan(8, 12, 0), false)
	res := decodeAdminResv(t, e.complete(t, r8, resvID, 1))
	require.NotNil(t, res.TreatmentRecordID)
	recID := *res.TreatmentRecordID

	otherRecID := e.completeForRecord(t, jan(7, 10, 0), "ほかの記録")

	staff2ID := insertActiveStaff(t, e.db, e.tenantID, "スタッフ2")
	menu2ID := insertMenuRow2(t, e.db, e.tenantID, "カラー", 3300, 45, true)

	cr := newCustomerRouter(t, e, jan(8, 12, 0), false)
	body := map[string]any{
		"staffId":    staff2ID,
		"totalPrice": 7700,
		"content":    "施術内容",
		"note":       "メモ",
		"items": []any{
			map[string]any{"menuId": menu2ID, "name": "カラー", "price": 3300, "durationMinutes": 45},
			map[string]any{"menuId": nil, "name": "追加パーツ", "price": 4400, "durationMinutes": nil},
		},
	}
	w := e.updateRecord(t, cr, recID, body)
	rec := decodeTreatmentRecord(t, w)

	assert.Equal(t, recID, rec.ID)
	assert.Equal(t, staff2ID, rec.StaffID)
	assert.Equal(t, "スタッフ2", rec.StaffName)
	require.NotNil(t, rec.TotalPrice)
	assert.Equal(t, 7700, *rec.TotalPrice)
	require.NotNil(t, rec.Content)
	assert.Equal(t, "施術内容", *rec.Content)
	require.NotNil(t, rec.Note)
	assert.Equal(t, "メモ", *rec.Note)
	require.NotNil(t, rec.RequestNote)
	assert.Equal(t, "ご要望", *rec.RequestNote)
	require.NotNil(t, rec.ReservationID)
	assert.Equal(t, resvID, *rec.ReservationID)
	require.Len(t, rec.Items, 2)
	assert.Equal(t, "カラー", rec.Items[0].Name)
	require.NotNil(t, rec.Items[0].MenuID)
	assert.Equal(t, menu2ID, *rec.Items[0].MenuID)
	assert.Equal(t, 3300, rec.Items[0].Price)
	require.NotNil(t, rec.Items[0].DurationMinutes)
	assert.Equal(t, 45, *rec.Items[0].DurationMinutes)
	assert.Equal(t, "追加パーツ", rec.Items[1].Name)
	assert.Nil(t, rec.Items[1].MenuID)
	assert.Equal(t, 4400, rec.Items[1].Price)
	assert.Nil(t, rec.Items[1].DurationMinutes)

	// re-read and confirm same values + order
	detail := decodeCustomer(t, doGetCustomer(t, cr, "shop", e.token, e.customerID))
	require.Len(t, detail.Records, 2)
	assert.Equal(t, rec, detail.Records[0])
	assert.Equal(t, model.TreatmentRecord{
		ID: otherRecID, VisitedOn: "2027-01-07", StaffID: e.staffID, StaffName: "スタッフ", TotalPrice: detail.Records[1].TotalPrice,
		ReservationID: detail.Records[1].ReservationID, UpdatedAt: detail.Records[1].UpdatedAt,
		StartTime: sp("10:00"), EndTime: sp("11:00"), ReservationVersion: ip(2),
		Items:         []model.TreatmentRecordItem{{MenuID: &e.menuID, Name: "ほかの記録", Price: 5500, DurationMinutes: ip(60)}},
		ReservedItems: []model.ReservedItem{{MenuID: &e.menuID, Name: "ほかの記録", Price: 5500}},
	}, detail.Records[1])

	// reservation items unchanged
	var origItems string
	require.NoError(t, e.db.QueryRow(
		`SELECT string_agg(menu_name, ',' ORDER BY created_at, id) FROM reservation_items WHERE reservation_id = $1 AND deleted_at IS NULL`,
		resvID,
	).Scan(&origItems))
	assert.Equal(t, "もとのメニュー", origItems)

	assert.Equal(t, "completed/3", e.state(t, resvID))
	assert.Equal(t, ip(3), rec.ReservationVersion)
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM reservations WHERE id = $1 AND total_price = 9900 AND staff_id = $2`, resvID, e.staffID))

	// what is left out becomes empty
	rec = decodeTreatmentRecord(t, e.updateRecord(t, cr, recID, map[string]any{"staffId": e.staffID, "items": []any{}}))
	assert.Nil(t, rec.TotalPrice)
	assert.Nil(t, rec.Content)
	assert.Nil(t, rec.Note)
	assert.Equal(t, []model.TreatmentRecordItem{}, rec.Items)
}

// completeForRecord completes a booking of the customer and returns the record ID.
func (e *adminResvEnv) completeForRecord(t *testing.T, start time.Time, itemName string) string {
	t.Helper()
	id := e.book(t, start)
	e.addItem(t, id, itemName, 5500, 60, jan(1, 0, 0))
	res := decodeAdminResv(t, e.completeWithKey(t, e.router(start, false), id, 1, e.nextKey(), map[string]any{
		"items": []any{map[string]any{"menuId": e.menuID, "name": itemName, "price": 5500, "durationMinutes": 60}},
	}))
	require.NotNil(t, res.TreatmentRecordID)
	return *res.TreatmentRecordID
}

// ---------- test 9: 検証 ----------

func TestTreatmentRecord_Validation(t *testing.T) {
	e := newAdminResvEnv(t)
	recID := e.completeForRecord(t, jan(8, 10, 0), "もと")
	cr := newCustomerRouter(t, e, jan(8, 12, 0), false)

	item := func(field string, value any) []any {
		it := map[string]any{"menuId": nil, "name": "A", "price": 100, "durationMinutes": nil}
		if field != "" {
			it[field] = value
		}
		return []any{it}
	}
	many := func(n int) []any {
		items := make([]any, n)
		for i := range items {
			items[i] = item("", nil)[0]
		}
		return items
	}
	// send changes one field of a good body. "(none)" leaves it out.
	send := func(field string, value any) *httptest.ResponseRecorder {
		body := map[string]any{"staffId": e.staffID, "items": []any{}}
		if value == "(none)" {
			delete(body, field)
		} else {
			body[field] = value
		}
		return e.updateRecord(t, cr, recID, body)
	}
	text := func(n int) string { return strings.Repeat("あ", n) }

	for _, tc := range []struct {
		field string
		good  []any
		bad   []any
	}{
		{"staffId", []any{strings.ToUpper(e.staffID)}, []any{"(none)", nil, "", "x", 1}},
		{"totalPrice", []any{"(none)", nil, 0, 20_000_000}, []any{-1, 20_000_001, 1.5, "100"}},
		{"content", []any{"(none)", nil, "", text(2000), " " + text(2000) + "\n", "a\n\tb"}, []any{text(2001), "a\x00b", "a\rb", 1}},
		{"note", []any{"(none)", nil, "", text(2000)}, []any{text(2001), "a\x07b"}},
		{"updatedAt", nil, []any{nil, 1}},
		{"items", []any{
			many(0), many(20), item("name", text(50)), item("name", " "+text(50)+" "),
			item("price", 0), item("price", 1_000_000), item("durationMinutes", 1), item("durationMinutes", 600),
			item("menuId", strings.ToUpper(e.menuID)),
		}, []any{
			"(none)", nil, "x", many(21), []any{nil}, []any{1},
			item("name", text(51)), item("name", ""), item("name", "  "), item("name", nil), item("name", "a\nb"),
			item("price", -1), item("price", 1_000_001), item("price", nil), item("price", "1"),
			item("durationMinutes", 0), item("durationMinutes", 601), item("menuId", "x"),
			item("extra", 1), item("extra", nil),
		}},
	} {
		for _, v := range tc.good {
			w := send(tc.field, v)
			assert.Equal(t, http.StatusOK, w.Code, "%s=%v %s", tc.field, v, w.Body)
		}
		for _, v := range tc.bad {
			w := send(tc.field, v)
			assert.Equal(t, http.StatusBadRequest, w.Code, "%s=%v", tc.field, v)
			assert.JSONEq(t, `{"error":"invalid request","fields":["`+tc.field+`"]}`, w.Body.String(), "%s=%v", tc.field, v)
		}
	}

	w := e.updateRecord(t, cr, recID, map[string]any{"totalPrice": -1, "content": 1, "note": 1})
	assert.JSONEq(t, `{"error":"invalid request","fields":["staffId","totalPrice","content","note","items"]}`, w.Body.String())
	w = e.updateRecord(t, cr, recID, map[string]any{"staffId": e.staffID, "items": []any{}, "visitedOn": "2027-01-01"})
	assert.JSONEq(t, `{"error":"invalid request","fields":[]}`, w.Body.String())
}

// Every field at its limit, in characters that take 4 bytes each.
func TestTreatmentRecord_LargestBody(t *testing.T) {
	e := newAdminResvEnv(t)
	recID := e.completeForRecord(t, jan(8, 10, 0), "もと")
	cr := newCustomerRouter(t, e, jan(8, 12, 0), false)

	items := make([]any, 20)
	for i := range items {
		items[i] = map[string]any{"menuId": e.menuID, "name": strings.Repeat("💅", 49) + string(rune('A'+i)), "price": 1_000_000, "durationMinutes": 600}
	}
	long := strings.Repeat("💅", 2000)
	rec := decodeTreatmentRecord(t, e.updateRecord(t, cr, recID, map[string]any{
		"staffId": e.staffID, "totalPrice": 1_000_000, "content": long, "note": long, "counselingNote": long, "items": items,
	}))
	require.NotNil(t, rec.CounselingNote)
	assert.Equal(t, long, *rec.CounselingNote)
	assert.Equal(t, long, *rec.Note)
	order := ""
	for _, item := range rec.Items {
		order += item.Name[len(item.Name)-1:]
	}
	assert.Equal(t, "ABCDEFGHIJKLMNOPQRST", order)

	w := e.updateRecord(t, cr, recID, map[string]any{"staffId": e.staffID, "items": []any{}, "note": strings.Repeat("a", 41*1024)})
	assert.JSONEq(t, `{"error":"invalid request","fields":[]}`, w.Body.String())
}

// ---------- test 10: 他店の担当者とメニュー ----------

func TestTreatmentRecord_CrossTenant(t *testing.T) {
	e := newAdminResvEnv(t)
	other10 := newAdminResvShop(t, e.db, "cross10-other")

	recID := e.completeForRecord(t, jan(8, 10, 0), "もと")
	cr := newCustomerRouter(t, e, jan(8, 12, 0), false)
	before := decodeCustomer(t, doGetCustomer(t, cr, "shop", e.token, e.customerID)).Records

	// other-tenant staff → 400 fields:["staffId"]
	w := e.updateRecord(t, cr, recID, map[string]any{"staffId": other10.staffID, "items": []any{}})
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), `"staffId"`)
	assert.NotContains(t, w.Body.String(), `"items"`)

	// deleted staff
	deletedStaffID := insertActiveStaff(t, e.db, e.tenantID, "削除済み")
	e.exec(t, `UPDATE staff SET deleted_at = now() WHERE id = $1`, deletedStaffID)
	w = e.updateRecord(t, cr, recID, map[string]any{"staffId": deletedStaffID, "items": []any{}})
	assert.JSONEq(t, `{"error":"invalid request","fields":["staffId"]}`, w.Body.String())

	// other-tenant menu → 400 fields:["items"]
	w = e.updateRecord(t, cr, recID, map[string]any{
		"staffId": e.staffID,
		"items":   []any{map[string]any{"menuId": other10.menuID, "name": "X", "price": 100}},
	})
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), `"items"`)
	assert.NotContains(t, w.Body.String(), `"staffId"`)

	// nothing changed
	assert.Equal(t, before, decodeCustomer(t, doGetCustomer(t, cr, "shop", e.token, e.customerID)).Records)

	// inactive staff → 200
	inactiveStaffID := insertInactiveStaff(t, e.db, e.tenantID, "停止中スタッフ")
	w = e.updateRecord(t, cr, recID, map[string]any{"staffId": inactiveStaffID, "items": []any{}})
	assert.Equal(t, http.StatusOK, w.Code)

	// inactive menu → 200
	inactiveMenuID := insertMenuRow2(t, e.db, e.tenantID, "停止メニュー", 1000, 30, false)
	w = e.updateRecord(t, cr, recID, map[string]any{
		"staffId": e.staffID,
		"items":   []any{map[string]any{"menuId": inactiveMenuID, "name": "停止メニュー", "price": 1000}},
	})
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---------- test 11: 取消後とその後 ----------

func TestTreatmentRecord_AfterReopen(t *testing.T) {
	e := newAdminResvEnv(t)
	resvID := e.book(t, jan(8, 10, 0))
	r8 := e.router(jan(8, 12, 0), false)
	cr := newCustomerRouter(t, e, jan(8, 12, 0), false)

	res := decodeAdminResv(t, e.complete(t, r8, resvID, 1))
	require.NotNil(t, res.TreatmentRecordID)
	oldRecID := *res.TreatmentRecordID

	decodeAdminResv(t, e.post(t, r8, resvID, "reopen", 2))
	w := e.updateRecord(t, cr, oldRecID, map[string]any{"staffId": e.staffID, "items": []any{}})
	assert.Equal(t, http.StatusNotFound, w.Code)

	res2 := decodeAdminResv(t, e.complete(t, r8, resvID, 3))
	require.NotNil(t, res2.TreatmentRecordID)
	newRecID := *res2.TreatmentRecordID
	assert.NotEqual(t, oldRecID, newRecID)

	w = e.updateRecord(t, cr, oldRecID, map[string]any{"staffId": e.staffID, "items": []any{}})
	assert.Equal(t, http.StatusNotFound, w.Code)

	w = e.updateRecord(t, cr, newRecID, map[string]any{"staffId": e.staffID, "items": []any{}})
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---------- test 12: ロールバックとPIIの非漏洩 ----------

func TestTreatmentRecord_RollbackOnFailure(t *testing.T) {
	e := newAdminResvEnv(t)
	resvID := e.book(t, jan(8, 10, 0))
	e.addItem(t, resvID, "もとのアイテム", 5500, 60, jan(1, 0, 0))
	e.exec(t, `UPDATE reservations SET request_note = 'ひみつの要望' WHERE id = $1`, resvID)
	e.exec(t, `UPDATE customers SET name = 'テスト 氏名' WHERE id = $1`, e.customerID)
	r8 := e.router(jan(8, 12, 0), false)
	res := decodeAdminResv(t, e.complete(t, r8, resvID, 1))
	require.NotNil(t, res.TreatmentRecordID)
	recID := *res.TreatmentRecordID

	beforeFail := decodeCustomer(t, doGetCustomer(t, newCustomerRouter(t, e, jan(8, 12, 0), false), "shop", e.token, e.customerID)).Records

	e.exec(t, `
		CREATE FUNCTION fail_tr_item() RETURNS trigger LANGUAGE plpgsql AS
			$$ BEGIN RAISE EXCEPTION 'fail テスト 氏名 09012345678 taro@example.com 施術内容 ひみつ'; END $$;
		CREATE TRIGGER fail_tr_item BEFORE INSERT ON treatment_record_items FOR EACH ROW EXECUTE FUNCTION fail_tr_item()`)

	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	cr := newCustomerRouter(t, e, jan(8, 12, 0), false)
	w := e.updateRecord(t, cr, recID, map[string]any{
		"staffId": e.staffID,
		"content": "施術内容",
		"items":   []any{map[string]any{"name": "新アイテム", "price": 1000}},
	})
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.JSONEq(t, `{"error":"internal error"}`, w.Body.String())

	for _, pii := range []string{"テスト 氏名", "09012345678", "taro@example.com", "施術内容", "ひみつ"} {
		assert.NotContains(t, w.Body.String(), pii)
		assert.NotContains(t, logged.String(), pii)
	}
	assert.Contains(t, logged.String(), "SQLSTATE P0001")

	assert.Equal(t, beforeFail, decodeCustomer(t, doGetCustomer(t, cr, "shop", e.token, e.customerID)).Records)
}

// ---------- test 13: 同時更新 ----------

func TestTreatmentRecord_ConcurrentUpdate(t *testing.T) {
	e := newAdminResvEnv(t)
	recID := e.completeForRecord(t, jan(8, 10, 0), "もと")
	cr := newCustomerRouter(t, e, jan(8, 12, 0), false)
	opened := e.recordUpdatedAt(t, recID)

	results := make([]*httptest.ResponseRecorder, 5)
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() {
			name := string(rune('A' + i))
			results[i] = doMenuRequest(t, cr, http.MethodPut, "/api/admin/tenants/shop/treatment-records/"+recID, e.token, map[string]any{
				"staffId": e.staffID, "updatedAt": opened, "counselingNote": "", "content": name,
				"items": []any{map[string]any{"name": name, "price": 1}, map[string]any{"name": name, "price": 2}},
			})
		})
	}
	wg.Wait()
	assert.Equal(t, map[string]int{"200": 1, "409 version conflict": 4}, countResults(results))

	recs := decodeCustomer(t, doGetCustomer(t, cr, "shop", e.token, e.customerID)).Records
	require.Len(t, recs, 1)
	require.Len(t, recs[0].Items, 2)
	assert.Equal(t, *recs[0].Content, recs[0].Items[0].Name)
	assert.Equal(t, *recs[0].Content, recs[0].Items[1].Name)
}

// Someone else saved after the record was opened: nothing may be overwritten.
func TestTreatmentRecord_ChangedByOthers(t *testing.T) {
	e := newAdminResvEnv(t)
	recID := e.completeForRecord(t, jan(8, 10, 0), "もと")
	cr := newCustomerRouter(t, e, jan(8, 12, 0), false)
	read := func() model.TreatmentRecord {
		return decodeCustomer(t, doGetCustomer(t, cr, "shop", e.token, e.customerID)).Records[0]
	}
	opened := read().UpdatedAt

	saved := decodeTreatmentRecord(t, e.updateRecord(t, cr, recID, map[string]any{
		"staffId": e.staffID, "updatedAt": opened, "content": "先の人", "items": []any{}}))
	assert.NotEqual(t, opened, saved.UpdatedAt)

	w := e.updateRecord(t, cr, recID, map[string]any{"staffId": e.staffID, "updatedAt": opened, "note": "後の人", "items": []any{}})
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.JSONEq(t, `{"error":"version conflict"}`, w.Body.String())
	assert.Equal(t, saved, read())

	// The answer to a save is enough to save again
	decodeTreatmentRecord(t, e.updateRecord(t, cr, recID, map[string]any{"staffId": e.staffID, "updatedAt": saved.UpdatedAt, "items": []any{}}))
}

// "Undo the visit" deletes the record. From a screen that was opened before
// someone else wrote into the record, it must not.
func TestTreatmentRecord_ReopenAfterChange(t *testing.T) {
	e := newAdminResvEnv(t)
	resvID := e.book(t, jan(8, 10, 0))
	otherID := e.book(t, jan(8, 12, 0))
	r := e.router(jan(8, 12, 0), false)
	cr := newCustomerRouter(t, e, jan(8, 12, 0), false)
	opened := decodeAdminResv(t, e.complete(t, r, resvID, 1))

	saved := decodeTreatmentRecord(t, e.updateRecord(t, cr, *opened.TreatmentRecordID, map[string]any{
		"staffId": e.staffID, "content": "ほかの人が書いた内容", "items": []any{}}))

	w := e.post(t, r, resvID, "reopen", opened.Version)
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.JSONEq(t, `{"error":"version conflict"}`, w.Body.String())
	assert.Equal(t, saved, decodeCustomer(t, doGetCustomer(t, cr, "shop", e.token, e.customerID)).Records[0])
	assert.Equal(t, "confirmed/1", e.state(t, otherID))

	// The answer to the save is enough to undo the visit
	require.NotNil(t, saved.ReservationVersion)
	decodeAdminResv(t, e.post(t, r, resvID, "reopen", *saved.ReservationVersion))
	assert.Equal(t, 0, e.count(t, `SELECT count(*) FROM treatment_records WHERE deleted_at IS NULL`))
}

// Reading while someone saves must not mix the old record with the new items.
func TestCustomerGet_WhileSaving(t *testing.T) {
	e := newAdminResvEnv(t)
	recID := e.completeForRecord(t, jan(8, 10, 0), "0")
	cr := newCustomerRouter(t, e, jan(8, 12, 0), false)
	e.exec(t, `UPDATE treatment_records SET content = '0' WHERE id = $1`, recID)

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := 1; ; i++ {
			select {
			case <-stop:
				return
			default:
				name := strconv.Itoa(i)
				w := e.updateRecord(t, cr, recID, map[string]any{
					"staffId": e.staffID, "content": name, "items": []any{map[string]any{"name": name, "price": i}}})
				assert.Equal(t, http.StatusOK, w.Code)
			}
		}
	})
	for range 300 {
		rec := decodeCustomer(t, doGetCustomer(t, cr, "shop", e.token, e.customerID)).Records[0]
		if !assert.Len(t, rec.Items, 1) || !assert.Equal(t, *rec.Content, rec.Items[0].Name) {
			break
		}
	}
	close(stop)
	wg.Wait()
}

// ---------- 予約との違いの印 ----------

func TestItemBadges(t *testing.T) {
	e := newAdminResvEnv(t)
	cr := newCustomerRouter(t, e, jan(20, 12, 0), false)
	menu2ID := insertMenuRow2(t, e.db, e.tenantID, "カラー", 3300, 45, true)

	readRecord := func(recID string) model.TreatmentRecord {
		t.Helper()
		recs := decodeCustomer(t, doGetCustomer(t, cr, "shop", e.token, e.customerID)).Records
		for _, r := range recs {
			if r.ID == recID {
				return r
			}
		}
		t.Fatalf("record %s not found", recID)
		return model.TreatmentRecord{}
	}

	// completeWith books a reservation with given menu items and completes it with given record items.
	// resItems: each element has menuId (string), name (string), price (int).
	// recItems: passed directly as the "items" array in the complete body.
	completeWith := func(start time.Time, resMenuIDs []string, resName string, resPrice int, recItems []any) (resvID, recID string) {
		t.Helper()
		resvID = e.book(t, start)
		for _, menuID := range resMenuIDs {
			e.exec(t, `INSERT INTO reservation_items (tenant_id, reservation_id, menu_id, menu_name, price, duration_minutes)
				VALUES ($1, $2, $3, $4, $5, 60)`, e.tenantID, resvID, menuID, resName, resPrice)
		}
		r := e.router(start.Add(time.Hour), false)
		res := decodeAdminResv(t, e.completeWithKey(t, r, resvID, 1, e.nextKey(), map[string]any{"items": recItems}))
		require.NotNil(t, res.TreatmentRecordID)
		return resvID, *res.TreatmentRecordID
	}

	mid1 := e.menuID
	mid2 := menu2ID

	recItem := func(menuID *string, name string, price int) map[string]any {
		if menuID == nil {
			return map[string]any{"menuId": nil, "name": name, "price": price}
		}
		return map[string]any{"menuId": *menuID, "name": name, "price": price}
	}

	// A → A: どちらもfalse
	_, recID := completeWith(jan(2, 10, 0), []string{mid1}, "A", 5500, []any{recItem(&mid1, "A", 5500)})
	rec := readRecord(recID)
	assert.False(t, rec.IsItemAdded, "A→A: isItemAdded")
	assert.False(t, rec.IsItemChanged, "A→A: isItemChanged")

	// A → A, B: 追加
	_, recID = completeWith(jan(3, 10, 0), []string{mid1}, "A", 5500, []any{recItem(&mid1, "A", 5500), recItem(&mid2, "B", 3300)})
	rec = readRecord(recID)
	assert.True(t, rec.IsItemAdded, "A→A,B: isItemAdded")
	assert.False(t, rec.IsItemChanged, "A→A,B: isItemChanged")

	// A → B: 変更
	_, recID = completeWith(jan(4, 10, 0), []string{mid1}, "A", 5500, []any{recItem(&mid2, "B", 3300)})
	rec = readRecord(recID)
	assert.False(t, rec.IsItemAdded, "A→B: isItemAdded")
	assert.True(t, rec.IsItemChanged, "A→B: isItemChanged")

	// A, B → A: 変更
	_, recID = completeWith(jan(5, 10, 0), []string{mid1, mid2}, "A+B", 5500, []any{recItem(&mid1, "A+B", 5500)})
	rec = readRecord(recID)
	assert.False(t, rec.IsItemAdded, "A,B→A: isItemAdded")
	assert.True(t, rec.IsItemChanged, "A,B→A: isItemChanged")

	// A → B, C: 追加と変更
	_, recID = completeWith(jan(6, 10, 0), []string{mid1}, "A", 5500, []any{recItem(&mid2, "B", 3300), recItem(&mid2, "C", 2200)})
	rec = readRecord(recID)
	assert.True(t, rec.IsItemAdded, "A→B,C: isItemAdded")
	assert.True(t, rec.IsItemChanged, "A→B,C: isItemChanged")

	// A 5500円 → A 5000円: 変更
	_, recID = completeWith(jan(7, 10, 0), []string{mid1}, "A", 5500, []any{recItem(&mid1, "A", 5000)})
	rec = readRecord(recID)
	assert.False(t, rec.IsItemAdded, "A 5500→A 5000: isItemAdded")
	assert.True(t, rec.IsItemChanged, "A 5500→A 5000: isItemChanged")

	// A → なし: 変更
	_, recID = completeWith(jan(8, 10, 0), []string{mid1}, "A", 5500, []any{})
	rec = readRecord(recID)
	assert.False(t, rec.IsItemAdded, "A→なし: isItemAdded")
	assert.True(t, rec.IsItemChanged, "A→なし: isItemChanged")

	// A, B → B, A: どちらもfalse（順番を変えても同じ）
	_, recID = completeWith(jan(9, 10, 0), []string{mid1, mid2}, "AB", 5500,
		[]any{recItem(&mid2, "AB", 5500), recItem(&mid1, "AB", 5500)})
	rec = readRecord(recID)
	assert.False(t, rec.IsItemAdded, "A,B→B,A: isItemAdded")
	assert.False(t, rec.IsItemChanged, "A,B→B,A: isItemChanged")

	// 記録のみのアイテムがnull menuId（round c: recorded側のnull）
	_, recID = completeWith(jan(10, 10, 0), []string{mid1}, "A", 5500, []any{recItem(nil, "A", 5500)})
	rec = readRecord(recID)
	assert.False(t, rec.IsItemAdded, "A→A(nullMenuId): isItemAdded")
	assert.False(t, rec.IsItemChanged, "A→A(nullMenuId): isItemChanged")

	// 記録のみのアイテムがnull menuId 料金変更（round c match, price diff → changed）
	_, recID = completeWith(jan(11, 10, 0), []string{mid1}, "A", 5500, []any{recItem(nil, "A", 5000)})
	rec = readRecord(recID)
	assert.False(t, rec.IsItemAdded, "A→A(null,5000): isItemAdded")
	assert.True(t, rec.IsItemChanged, "A→A(null,5000): isItemChanged")

	// record without reservation → ReservedItems nil, both flags false
	recNoResvID := insertTreatmentRecord(t, e.db, e.tenantID, e.customerID, e.staffID, nil, "2027-01-15", nil)
	insertTreatmentRecordItem(t, e.db, e.tenantID, recNoResvID, &e.menuID, "メニュー", 5500, ip(60))
	rec = readRecord(recNoResvID)
	assert.Nil(t, rec.ReservedItems)
	assert.False(t, rec.IsItemAdded)
	assert.False(t, rec.IsItemChanged)

	// deleted reservation items are not compared
	resvID2 := e.book(t, jan(16, 10, 0))
	e.addItem(t, resvID2, "削除済み", 9900, 60, jan(1, 0, 0))
	e.addItem(t, resvID2, "有効", 5500, 60, jan(1, 0, 1))
	e.exec(t, `UPDATE reservation_items SET deleted_at = now() WHERE menu_name = '削除済み'`)
	r16 := e.router(jan(16, 12, 0), false)
	res16 := decodeAdminResv(t, e.completeWithKey(t, r16, resvID2, 1, e.nextKey(), map[string]any{
		"items": []any{recItem(&mid1, "有効", 5500)},
	}))
	require.NotNil(t, res16.TreatmentRecordID)
	rec16 := readRecord(*res16.TreatmentRecordID)
	require.Len(t, rec16.ReservedItems, 1)
	assert.Equal(t, "有効", rec16.ReservedItems[0].Name)
	assert.False(t, rec16.IsItemAdded)
	assert.False(t, rec16.IsItemChanged)
}
