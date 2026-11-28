package server

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPBKDF2SHA256KnownVector(t *testing.T) {
	got := hex.EncodeToString(pbkdf2SHA256([]byte("password"), []byte("salt"), 1, 32))
	const want = "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b"
	if got != want {
		t.Fatalf("PBKDF2 vector mismatch: got %s want %s", got, want)
	}
}

func TestPasswordHashRoundTrip(t *testing.T) {
	encoded, err := hashPassword("StuA@12345")
	if err != nil {
		t.Fatalf("hashPassword: %v", err)
	}
	if !verifyPassword(encoded, "StuA@12345") {
		t.Fatalf("correct password did not verify")
	}
	if verifyPassword(encoded, "StuA@123456") {
		t.Fatalf("incorrect password unexpectedly verified")
	}
}

type apiResponse struct {
	StatusCode int
	Code       string
	Message    string
	Data       json.RawMessage
	TraceID    string
}

type testAPI struct {
	t      *testing.T
	server *Server
	http   *httptest.Server
	now    time.Time
	base   time.Time
}

func newTestAPI(t *testing.T) *testAPI {
	t.Helper()
	base := time.Now().In(displayLocation).Truncate(time.Second)
	a := &testAPI{t: t, now: base, base: base}
	app, err := New(Options{
		DBPath: filepath.Join(t.TempDir(), "test.db"),
		Now:    func() time.Time { return a.now },
	})
	if err != nil {
		t.Fatalf("New server: %v", err)
	}
	a.server = app
	a.http = httptest.NewServer(app)
	t.Cleanup(func() {
		a.http.Close()
		_ = app.Close()
	})
	return a
}

func (a *testAPI) do(method, path, token, idemKey string, body any) apiResponse {
	a.t.Helper()
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			a.t.Fatalf("marshal request: %v", err)
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequest(method, a.http.URL+path, reader)
	if err != nil {
		a.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}
	resp, err := a.http.Client().Do(req)
	if err != nil {
		a.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		a.t.Fatalf("read response: %v", err)
	}
	var env struct {
		Code    string          `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
		TraceID string          `json:"traceId"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		a.t.Fatalf("%s %s returned non-envelope response %d: %s", method, path, resp.StatusCode, raw)
	}
	if len(env.TraceID) < 8 {
		a.t.Fatalf("traceId too short: %q", env.TraceID)
	}
	return apiResponse{
		StatusCode: resp.StatusCode,
		Code:       env.Code,
		Message:    env.Message,
		Data:       env.Data,
		TraceID:    env.TraceID,
	}
}

func (a *testAPI) login(username, password string) string {
	a.t.Helper()
	r := a.do(http.MethodPost, "/api/auth/login", "", "", map[string]any{
		"username": username,
		"password": password,
	})
	if r.StatusCode != http.StatusOK || r.Code != "OK" {
		a.t.Fatalf("login %s failed: status=%d code=%s message=%s", username, r.StatusCode, r.Code, r.Message)
	}
	var data struct {
		AccessToken string `json:"accessToken"`
		TokenType   string `json:"tokenType"`
		ExpiresIn   int    `json:"expiresIn"`
	}
	if err := json.Unmarshal(r.Data, &data); err != nil {
		a.t.Fatalf("decode login data: %v", err)
	}
	if data.AccessToken == "" || data.TokenType != "Bearer" || data.ExpiresIn < 7200 {
		a.t.Fatalf("invalid login payload: %+v", data)
	}
	return data.AccessToken
}

func (a *testAPI) decode(r apiResponse) map[string]any {
	a.t.Helper()
	if r.Code != "OK" {
		a.t.Fatalf("expected success, got status=%d code=%s message=%s", r.StatusCode, r.Code, r.Message)
	}
	var data map[string]any
	if err := json.Unmarshal(r.Data, &data); err != nil {
		a.t.Fatalf("decode data: %v (%s)", err, r.Data)
	}
	return data
}

func (a *testAPI) expect(r apiResponse, status int, code string) map[string]any {
	a.t.Helper()
	if r.StatusCode != status || r.Code != code {
		a.t.Fatalf("expected %d/%s, got %d/%s (%s)", status, code, r.StatusCode, r.Code, r.Message)
	}
	if code != "OK" && string(r.Data) != "null" {
		a.t.Fatalf("error response data must be null, got %s", r.Data)
	}
	if r.Code == "OK" {
		return a.decode(r)
	}
	return nil
}

func (a *testAPI) myRequests(token, query string) map[string]any {
	a.t.Helper()
	r := a.do(http.MethodGet, "/api/borrow-requests/me"+query, token, "", nil)
	return a.expect(r, http.StatusOK, "OK")
}

func (a *testAPI) listEquipments(token, query string) map[string]any {
	a.t.Helper()
	r := a.do(http.MethodGet, "/api/equipments"+query, token, "", nil)
	return a.expect(r, http.StatusOK, "OK")
}

func (a *testAPI) futureStart(hours int) string {
	return a.base.Add(time.Duration(hours) * time.Hour).Format(time.RFC3339)
}

func (a *testAPI) futureEnd(hours int) string {
	return a.base.Add(time.Duration(hours) * time.Hour).Format(time.RFC3339)
}

func windowQuery(start, end string) string {
	q := url.Values{}
	q.Set("startTime", start)
	q.Set("endTime", end)
	return "?" + q.Encode()
}

func num(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case int64:
		return x
	case int:
		return int64(x)
	default:
		return 0
	}
}

func listItems(t *testing.T, data map[string]any) []map[string]any {
	t.Helper()
	raw, ok := data["list"].([]any)
	if !ok {
		t.Fatalf("list missing or wrong type: %#v", data["list"])
	}
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("list item wrong type")
		}
		out = append(out, m)
	}
	return out
}

func TestLoginAndPermissionEnvelope(t *testing.T) {
	a := newTestAPI(t)

	bad := a.do(http.MethodPost, "/api/auth/login", "", "", map[string]any{
		"username": "stu_a",
		"password": "wrong-password",
	})
	a.expect(bad, http.StatusUnauthorized, "UNAUTHORIZED")

	missingUser := a.do(http.MethodPost, "/api/auth/login", "", "", map[string]any{
		"username": "nobody",
		"password": "Nobody@123",
	})
	a.expect(missingUser, http.StatusUnauthorized, "UNAUTHORIZED")

	a.expect(a.do(http.MethodPost, "/api/auth/login", "", "", map[string]any{
		"username": "stu_a",
	}), http.StatusBadRequest, "VALIDATION_FAILED")

	student := a.login("stu_a", "StuA@12345")
	_ = a.login("stu_b", "StuB@12345")
	admin := a.login("admin", "Admin@12345")

	a.expect(a.do(http.MethodGet, "/api/equipments", "", "", nil), http.StatusUnauthorized, "UNAUTHORIZED")
	a.expect(a.do(http.MethodGet, "/api/equipments", "bad-token", "", nil), http.StatusUnauthorized, "UNAUTHORIZED")
	a.expect(a.do(http.MethodGet, "/api/borrow-requests", student, "", nil), http.StatusForbidden, "FORBIDDEN")

	r := a.do(http.MethodGet, "/api/equipments", student, "", nil)
	data := a.expect(r, http.StatusOK, "OK")
	items := listItems(t, data)
	if len(items) != 3 || num(items[0]["id"]) != 1 || num(items[1]["id"]) != 2 || num(items[2]["id"]) != 3 {
		t.Fatalf("seed equipment unexpected: %#v", items)
	}
	if items[2]["status"] != equipmentMaintenance {
		t.Fatalf("equipment 3 should be in maintenance")
	}
	if num(data["total"]) != 3 || num(data["page"]) != 1 || num(data["size"]) != 10 {
		t.Fatalf("pagination defaults wrong: %#v", data)
	}

	createBody := map[string]any{"name": "越权设备", "model": "X", "totalQuantity": 1}
	a.expect(a.do(http.MethodPost, "/api/equipments", student, "student-equipment-key", createBody),
		http.StatusForbidden, "FORBIDDEN")

	a.expect(a.do(http.MethodPost, "/api/equipments", admin, "", createBody),
		http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED")
}

func TestEquipmentCreateUpdateAndIdempotency(t *testing.T) {
	a := newTestAPI(t)
	admin := a.login("admin", "Admin@12345")
	student := a.login("stu_a", "StuA@12345")

	body := map[string]any{
		"name":          "信号发生器",
		"model":         "DG1022Z",
		"category":      "仪器",
		"totalQuantity": 2,
	}
	first := a.do(http.MethodPost, "/api/equipments", admin, "equip-create-key", body)
	data := a.expect(first, http.StatusCreated, "OK")
	equipmentID := num(data["id"])
	if equipmentID <= 3 {
		t.Fatalf("new equipment id should be > 3, got %d", equipmentID)
	}
	if num(data["availableQuantity"]) != 2 || num(data["totalQuantity"]) != 2 {
		t.Fatalf("created availability wrong: %#v", data)
	}
	if data["status"] != "AVAILABLE" {
		t.Fatalf("default status wrong: %#v", data)
	}

	replay := a.do(http.MethodPost, "/api/equipments", admin, "equip-create-key", body)
	replayData := a.expect(replay, http.StatusOK, "OK")
	if num(replayData["id"]) != equipmentID {
		t.Fatalf("idempotent replay returned a different id")
	}

	conflictingBody := map[string]any{
		"name":          "信号发生器",
		"model":         "DG1022Z",
		"category":      "仪器",
		"totalQuantity": 3,
	}
	a.expect(a.do(http.MethodPost, "/api/equipments", admin, "equip-create-key", conflictingBody),
		http.StatusConflict, "IDEMPOTENCY_KEY_CONFLICT")

	a.expect(a.do(http.MethodPost, "/api/equipments", admin, "equip-create-dup", body),
		http.StatusConflict, "DUPLICATE_EQUIPMENT")

	invalid := map[string]any{"name": "", "model": "X", "totalQuantity": 0}
	a.expect(a.do(http.MethodPost, "/api/equipments", admin, "equip-invalid", invalid),
		http.StatusBadRequest, "VALIDATION_FAILED")

	invalidRetired := map[string]any{"name": "新设备", "model": "R1", "totalQuantity": 1, "status": "RETIRED"}
	a.expect(a.do(http.MethodPost, "/api/equipments", admin, "equip-retired-create", invalidRetired),
		http.StatusBadRequest, "VALIDATION_FAILED")

	a.expect(a.do(http.MethodGet, "/api/equipments?status=BAD", student, "", nil),
		http.StatusBadRequest, "VALIDATION_FAILED")
	a.expect(a.do(http.MethodGet, "/api/equipments?page=abc", student, "", nil),
		http.StatusBadRequest, "VALIDATION_FAILED")
	a.expect(a.do(http.MethodGet, "/api/equipments?startTime="+url.QueryEscape(a.futureStart(10)), student, "", nil),
		http.StatusBadRequest, "INVALID_TIME_RANGE")
	a.expect(a.do(http.MethodGet, "/api/equipments"+windowQuery(a.futureStart(10), a.futureEnd(9)), student, "", nil),
		http.StatusBadRequest, "INVALID_TIME_RANGE")
	a.expect(a.do(http.MethodGet, "/api/equipments?startTime=2026-12-01", student, "", nil),
		http.StatusBadRequest, "INVALID_TIME_RANGE")

	patched := a.do(http.MethodPatch, fmt.Sprintf("/api/equipments/%d", equipmentID), admin, "", map[string]any{
		"remark": "C-101",
		"status": "MAINTENANCE",
	})
	patchedData := a.expect(patched, http.StatusOK, "OK")
	if patchedData["remark"] != "C-101" || patchedData["status"] != "MAINTENANCE" {
		t.Fatalf("patch did not apply: %#v", patchedData)
	}

	a.expect(a.do(http.MethodPatch, "/api/equipments/99999", admin, "", map[string]any{"remark": "x"}),
		http.StatusNotFound, "RESOURCE_NOT_FOUND")
	a.expect(a.do(http.MethodPatch, fmt.Sprintf("/api/equipments/%d", equipmentID), student, "", map[string]any{"remark": "x"}),
		http.StatusForbidden, "FORBIDDEN")
	a.expect(a.do(http.MethodPatch, fmt.Sprintf("/api/equipments/%d", equipmentID), admin, "", map[string]any{"status": "BROKEN"}),
		http.StatusBadRequest, "VALIDATION_FAILED")

	a.expect(a.do(http.MethodPatch, fmt.Sprintf("/api/equipments/%d", equipmentID), admin, "", map[string]any{
		"name": "示波器", "model": "DS1102Z-E",
	}), http.StatusConflict, "DUPLICATE_EQUIPMENT")

	// A terminal RETIRED state cannot transition back.
	a.expect(a.do(http.MethodPatch, fmt.Sprintf("/api/equipments/%d", equipmentID), admin, "", map[string]any{"status": "AVAILABLE"}),
		http.StatusOK, "OK")
	a.expect(a.do(http.MethodPatch, fmt.Sprintf("/api/equipments/%d", equipmentID), admin, "", map[string]any{"status": "RETIRED"}),
		http.StatusOK, "OK")
	a.expect(a.do(http.MethodPatch, fmt.Sprintf("/api/equipments/%d", equipmentID), admin, "", map[string]any{"status": "AVAILABLE"}),
		http.StatusConflict, "INVALID_STATE_TRANSITION")
}

func TestBorrowLifecycleIdempotencyAndOverdue(t *testing.T) {
	a := newTestAPI(t)
	studentA := a.login("stu_a", "StuA@12345")
	studentB := a.login("stu_b", "StuB@12345")
	admin := a.login("admin", "Admin@12345")

	start := a.futureStart(24)
	end := a.futureEnd(26)
	body := map[string]any{
		"equipmentId": 1,
		"quantity":    1,
		"startTime":   start,
		"endTime":     end,
		"purpose":     "模电实验",
	}
	createdResp := a.do(http.MethodPost, "/api/borrow-requests", studentA, "borrow-lifecycle-key", body)
	created := a.expect(createdResp, http.StatusCreated, "OK")
	id := num(created["id"])
	if id == 0 || created["state"] != statePending {
		t.Fatalf("invalid created request: %#v", created)
	}
	if created["equipmentName"] != "示波器" || created["equipmentModel"] != "DS1102Z-E" ||
		created["username"] != "stu_a" || num(created["userId"]) != 1 {
		t.Fatalf("redundant fields wrong: %#v", created)
	}
	if created["reviewerId"] != nil || created["reviewerName"] != nil || created["reviewTime"] != nil {
		t.Fatalf("pending request should have null reviewer data: %#v", created)
	}
	if created["overdue"] != false || num(created["overdueDays"]) != 0 {
		t.Fatalf("pending request cannot be overdue: %#v", created)
	}
	for _, key := range []string{"startTime", "endTime", "createdAt", "updatedAt"} {
		value, _ := created[key].(string)
		if !strings.Contains(value, "T") || (!strings.HasSuffix(value, "Z") && !strings.Contains(value[10:], "+") && !strings.Contains(value[10:], "-")) {
			t.Fatalf("%s is not an ISO-8601 value with offset: %q", key, value)
		}
	}

	replayedResp := a.do(http.MethodPost, "/api/borrow-requests", studentA, "borrow-lifecycle-key", body)
	replayed := a.expect(replayedResp, http.StatusOK, "OK")
	if num(replayed["id"]) != id {
		t.Fatalf("replay changed id: first=%d replay=%d", id, num(replayed["id"]))
	}

	conflictBody := map[string]any{
		"equipmentId": 1,
		"quantity":    1,
		"startTime":   start,
		"endTime":     end,
		"purpose":     "另一个实验",
	}
	a.expect(a.do(http.MethodPost, "/api/borrow-requests", studentA, "borrow-lifecycle-key", conflictBody),
		http.StatusConflict, "IDEMPOTENCY_KEY_CONFLICT")

	mine := listItems(t, a.myRequests(studentA, ""))
	if len(mine) != 1 || num(mine[0]["id"]) != id {
		t.Fatalf("my requests wrong: %#v", mine)
	}
	a.expect(a.do(http.MethodGet, fmt.Sprintf("/api/borrow-requests/%d", id), studentA, "", nil),
		http.StatusOK, "OK")
	a.expect(a.do(http.MethodGet, fmt.Sprintf("/api/borrow-requests/%d", id), studentB, "", nil),
		http.StatusForbidden, "NOT_OWNER")
	a.expect(a.do(http.MethodGet, "/api/borrow-requests/999999", studentA, "", nil),
		http.StatusNotFound, "RESOURCE_NOT_FOUND")

	adminList := a.expect(a.do(http.MethodGet, "/api/borrow-requests?state=PENDING", admin, "", nil),
		http.StatusOK, "OK")
	if len(listItems(t, adminList)) != 1 {
		t.Fatalf("admin pending list should contain one request")
	}

	a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/review", id), studentA, "", map[string]any{
		"decision": "APPROVED",
	}), http.StatusForbidden, "FORBIDDEN")

	approved := a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/review", id), admin, "", map[string]any{
		"decision": "APPROVED",
	}), http.StatusOK, "OK")
	if approved["state"] != stateApproved || approved["reviewerName"] != "admin" || approved["reviewerId"] == nil {
		t.Fatalf("approval data wrong: %#v", approved)
	}

	a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/review", id), admin, "", map[string]any{
		"decision": "REJECTED", "reason": "重复审批",
	}), http.StatusConflict, "INVALID_STATE_TRANSITION")

	picked := a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/pickup", id), admin, "", nil),
		http.StatusOK, "OK")
	if picked["state"] != stateBorrowed || picked["pickupTime"] == nil {
		t.Fatalf("pickup data wrong: %#v", picked)
	}
	a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/pickup", id), admin, "", nil),
		http.StatusConflict, "INVALID_STATE_TRANSITION")

	// Advance 25 hours past endTime (and log in again because the token expires).
	a.now = a.base.Add(26*time.Hour + 25*time.Hour)
	admin = a.login("admin", "Admin@12345")
	studentA = a.login("stu_a", "StuA@12345")
	returned := a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/return", id), admin, "", nil),
		http.StatusOK, "OK")
	if returned["state"] != stateReturned || returned["returnTime"] == nil {
		t.Fatalf("return data wrong: %#v", returned)
	}
	if returned["overdue"] != true || num(returned["overdueDays"]) != 2 {
		t.Fatalf("expected 2 overdue days, got overdue=%v days=%v", returned["overdue"], returned["overdueDays"])
	}
	a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/return", id), admin, "", nil),
		http.StatusConflict, "INVALID_STATE_TRANSITION")

	// The returned terminal state releases the quota for the exact window.
	listData := a.listEquipments(studentA, windowQuery(start, end))
	for _, item := range listItems(t, listData) {
		if num(item["id"]) == 1 {
			if num(item["availableQuantity"]) != 1 {
				t.Fatalf("quantity was not released after return: %#v", item)
			}
		}
	}
}

func TestBorrowValidationAndAvailability(t *testing.T) {
	a := newTestAPI(t)
	studentA := a.login("stu_a", "StuA@12345")
	studentB := a.login("stu_b", "StuB@12345")
	admin := a.login("admin", "Admin@12345")

	start := a.futureStart(48)
	end := a.futureEnd(50)
	valid := map[string]any{
		"equipmentId": 1,
		"quantity":    1,
		"startTime":   start,
		"endTime":     end,
		"purpose":     "课程实验",
	}

	a.expect(a.do(http.MethodPost, "/api/borrow-requests", studentA, "", valid),
		http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED")
	a.expect(a.do(http.MethodPost, "/api/borrow-requests", studentA, "time-bad-format", map[string]any{
		"equipmentId": 1, "startTime": "2026-12-01 10:00:00", "endTime": end, "purpose": "x",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	a.expect(a.do(http.MethodPost, "/api/borrow-requests", studentA, "time-backwards", map[string]any{
		"equipmentId": 1, "startTime": end, "endTime": start, "purpose": "x",
	}), http.StatusBadRequest, "INVALID_TIME_RANGE")
	pastStart := a.base.Add(-10 * time.Minute).Format(time.RFC3339)
	a.expect(a.do(http.MethodPost, "/api/borrow-requests", studentA, "time-past2", map[string]any{
		"equipmentId": 1, "startTime": pastStart, "endTime": end, "purpose": "x",
	}), http.StatusBadRequest, "INVALID_TIME_RANGE")
	tooLongEnd := a.base.Add(48*time.Hour + 7*24*time.Hour + time.Minute).Format(time.RFC3339)
	a.expect(a.do(http.MethodPost, "/api/borrow-requests", studentA, "time-long", map[string]any{
		"equipmentId": 1, "startTime": start, "endTime": tooLongEnd, "purpose": "x",
	}), http.StatusBadRequest, "INVALID_TIME_RANGE")
	a.expect(a.do(http.MethodPost, "/api/borrow-requests", studentA, "missing-device", map[string]any{
		"equipmentId": 9999, "startTime": start, "endTime": end, "purpose": "x",
	}), http.StatusNotFound, "RESOURCE_NOT_FOUND")
	a.expect(a.do(http.MethodPost, "/api/borrow-requests", studentA, "maintenance", map[string]any{
		"equipmentId": 3, "startTime": start, "endTime": end, "purpose": "x",
	}), http.StatusConflict, "EQUIPMENT_UNAVAILABLE")
	a.expect(a.do(http.MethodPost, "/api/borrow-requests", studentA, "too-many", map[string]any{
		"equipmentId": 1, "quantity": 2, "startTime": start, "endTime": end, "purpose": "x",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	a.expect(a.do(http.MethodPost, "/api/borrow-requests", studentA, "bad-purpose", map[string]any{
		"equipmentId": 1, "startTime": start, "endTime": end, "purpose": strings.Repeat("过", 201),
	}), http.StatusBadRequest, "VALIDATION_FAILED")

	created := a.expect(a.do(http.MethodPost, "/api/borrow-requests", studentA, "availability-first", valid),
		http.StatusCreated, "OK")
	firstID := num(created["id"])

	a.expect(a.do(http.MethodPost, "/api/borrow-requests", studentB, "availability-overlap", valid),
		http.StatusConflict, "INSUFFICIENT_AVAILABILITY")

	adjacent := map[string]any{
		"equipmentId": 1,
		"startTime":   end,
		"endTime":     a.futureEnd(52),
		"purpose":     "首尾相接",
	}
	adjacentResp := a.do(http.MethodPost, "/api/borrow-requests", studentB, "availability-adjacent", adjacent)
	adjacentData := a.expect(adjacentResp, http.StatusCreated, "OK")
	adjacentID := num(adjacentData["id"])

	// A student cannot cancel someone else's request.
	a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/cancel", firstID), studentB, "", nil),
		http.StatusForbidden, "NOT_OWNER")

	cancelled := a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/cancel", firstID), studentA, "", nil),
		http.StatusOK, "OK")
	if cancelled["state"] != stateCancelled {
		t.Fatalf("cancel did not change state")
	}
	a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/cancel", firstID), studentA, "", nil),
		http.StatusConflict, "INVALID_STATE_TRANSITION")

	// The cancelled quota is released, so a new overlapping request succeeds.
	a.expect(a.do(http.MethodPost, "/api/borrow-requests", studentA, "availability-after-cancel", valid),
		http.StatusCreated, "OK")

	// Adjacent window remains booked independently.
	a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/cancel", adjacentID), studentB, "", nil),
		http.StatusOK, "OK")

	// Student B sees only its own records.
	mineB := a.myRequests(studentB, "")
	for _, item := range listItems(t, mineB) {
		if num(item["userId"]) != 2 {
			t.Fatalf("student B received another user's request: %#v", item)
		}
	}

	// Window availability is reflected in equipment listing.
	listData := a.listEquipments(studentA, windowQuery(start, end))
	for _, item := range listItems(t, listData) {
		if num(item["id"]) == 1 && num(item["availableQuantity"]) != 0 {
			t.Fatalf("expected equipment 1 fully occupied, got %#v", item)
		}
	}

	// Admin filter validation.
	a.expect(a.do(http.MethodGet, "/api/borrow-requests?state=NOPE", admin, "", nil),
		http.StatusBadRequest, "VALIDATION_FAILED")
	a.expect(a.do(http.MethodGet, "/api/borrow-requests?equipmentId=abc", admin, "", nil),
		http.StatusBadRequest, "VALIDATION_FAILED")
	a.expect(a.do(http.MethodGet, "/api/borrow-requests?userId=0", admin, "", nil),
		http.StatusBadRequest, "VALIDATION_FAILED")

	wide := a.listEquipments(studentA, "?page=1&size=1000")
	if num(wide["size"]) != 50 {
		t.Fatalf("size must clamp to 50, got %v", wide["size"])
	}
}

func TestReviewRejectionAndSelfApproval(t *testing.T) {
	a := newTestAPI(t)
	student := a.login("stu_a", "StuA@12345")
	admin := a.login("admin", "Admin@12345")

	start := a.futureStart(72)
	end := a.futureEnd(74)
	created := a.expect(a.do(http.MethodPost, "/api/borrow-requests", student, "review-reject-key", map[string]any{
		"equipmentId": 2, "quantity": 2, "startTime": start, "endTime": end, "purpose": "测试评审",
	}), http.StatusCreated, "OK")
	id := num(created["id"])

	a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/review", id), admin, "", map[string]any{
		"decision": "REJECTED",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/review", id), admin, "", map[string]any{
		"decision": "MAYBE",
	}), http.StatusBadRequest, "VALIDATION_FAILED")

	rejected := a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/review", id), admin, "", map[string]any{
		"decision": "REJECTED", "reason": "同一时段设备已安排校准",
	}), http.StatusOK, "OK")
	if rejected["state"] != stateRejected || rejected["rejectReason"] != "同一时段设备已安排校准" ||
		rejected["reviewerName"] != "admin" {
		t.Fatalf("rejection snapshot wrong: %#v", rejected)
	}
	a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/cancel", id), student, "", nil),
		http.StatusConflict, "INVALID_STATE_TRANSITION")

	// Rejection releases quota.
	available := 0
	for _, item := range listItems(t, a.listEquipments(student, windowQuery(start, end))) {
		if num(item["id"]) == 2 {
			available = int(num(item["availableQuantity"]))
		}
	}
	if available != 3 {
		t.Fatalf("rejected request must release quota, available=%d", available)
	}

	// ADMIN may submit, but cannot approve their own request.
	own := a.expect(a.do(http.MethodPost, "/api/borrow-requests", admin, "admin-self-approval", map[string]any{
		"equipmentId": 2, "quantity": 1, "startTime": start, "endTime": end, "purpose": "管理员自测",
	}), http.StatusCreated, "OK")
	a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/review", num(own["id"])), admin, "", map[string]any{
		"decision": "APPROVED",
	}), http.StatusForbidden, "SELF_APPROVAL_FORBIDDEN")

	// Approving and cancelling an APPROVED request releases quota.
	studentReq := a.expect(a.do(http.MethodPost, "/api/borrow-requests", student, "approved-cancel", map[string]any{
		"equipmentId": 2, "quantity": 1, "startTime": start, "endTime": end, "purpose": "审批后取消",
	}), http.StatusCreated, "OK")
	approved := a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/review", num(studentReq["id"])), admin, "", map[string]any{
		"decision": "APPROVED", "reason": "这个理由在通过时应被忽略",
	}), http.StatusOK, "OK")
	if approved["state"] != stateApproved || approved["rejectReason"] != nil {
		t.Fatalf("approval state wrong: %#v", approved)
	}
	cancelled := a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/cancel", num(studentReq["id"])), admin, "", nil),
		http.StatusOK, "OK")
	if cancelled["state"] != stateCancelled {
		t.Fatalf("approved request should be cancellable")
	}
}

func TestEquipmentActiveRequestGuards(t *testing.T) {
	a := newTestAPI(t)
	student := a.login("stu_a", "StuA@12345")
	admin := a.login("admin", "Admin@12345")

	createdEq := a.expect(a.do(http.MethodPost, "/api/equipments", admin, "guards-equipment", map[string]any{
		"name": "频谱分析仪", "model": "SSA3021X", "category": "仪器", "totalQuantity": 3, "remark": "D-110",
	}), http.StatusCreated, "OK")
	eqID := num(createdEq["id"])

	start := a.futureStart(120)
	end := a.futureEnd(122)
	createdReq := a.expect(a.do(http.MethodPost, "/api/borrow-requests", student, "guards-request", map[string]any{
		"equipmentId": eqID, "quantity": 2, "startTime": start, "endTime": end, "purpose": "射频实验",
	}), http.StatusCreated, "OK")

	a.expect(a.do(http.MethodPatch, fmt.Sprintf("/api/equipments/%d", eqID), admin, "", map[string]any{
		"totalQuantity": 1,
	}), http.StatusConflict, "QUANTITY_REDUCTION_NOT_ALLOWED")
	a.expect(a.do(http.MethodPatch, fmt.Sprintf("/api/equipments/%d", eqID), admin, "", map[string]any{
		"status": "RETIRED",
	}), http.StatusConflict, "ACTIVE_REQUESTS_EXIST")

	// Maintenance does not cancel an existing effective request; it only blocks
	// new submissions.
	a.expect(a.do(http.MethodPatch, fmt.Sprintf("/api/equipments/%d", eqID), admin, "", map[string]any{
		"status": "MAINTENANCE", "totalQuantity": 4,
	}), http.StatusOK, "OK")
	a.expect(a.do(http.MethodGet, fmt.Sprintf("/api/borrow-requests/%d", num(createdReq["id"])), student, "", nil),
		http.StatusOK, "OK")
	a.expect(a.do(http.MethodPost, "/api/borrow-requests", student, "guards-maintenance-block", map[string]any{
		"equipmentId": eqID, "startTime": start, "endTime": end, "purpose": "应被拦截",
	}), http.StatusConflict, "EQUIPMENT_UNAVAILABLE")

	a.expect(a.do(http.MethodPost, fmt.Sprintf("/api/borrow-requests/%d/cancel", num(createdReq["id"])), student, "", nil),
		http.StatusOK, "OK")

	retired := a.expect(a.do(http.MethodPatch, fmt.Sprintf("/api/equipments/%d", eqID), admin, "", map[string]any{
		"status": "RETIRED", "totalQuantity": 2,
	}), http.StatusOK, "OK")
	if retired["status"] != "RETIRED" {
		t.Fatalf("equipment should be retired")
	}
	a.expect(a.do(http.MethodPatch, fmt.Sprintf("/api/equipments/%d", eqID), admin, "", map[string]any{
		"status": "MAINTENANCE",
	}), http.StatusConflict, "INVALID_STATE_TRANSITION")
	a.expect(a.do(http.MethodPatch, fmt.Sprintf("/api/equipments/%d", eqID), admin, "", map[string]any{
		"status": "RETIRED",
	}), http.StatusOK, "OK")
}

func TestPaginationFilteringAndSorting(t *testing.T) {
	a := newTestAPI(t)
	student := a.login("stu_a", "StuA@12345")
	admin := a.login("admin", "Admin@12345")

	ids := make([]int64, 0, 3)
	for i := 0; i < 3; i++ {
		start := a.base.Add(time.Duration(24*(i+1)) * time.Hour)
		end := start.Add(time.Hour)
		r := a.expect(a.do(http.MethodPost, "/api/borrow-requests", student, fmt.Sprintf("paging-%d", i), map[string]any{
			"equipmentId": 2,
			"quantity":    1,
			"startTime":   start.Format(time.RFC3339),
			"endTime":     end.Format(time.RFC3339),
			"purpose":     fmt.Sprintf("分页实验 %d", i),
		}), http.StatusCreated, "OK")
		ids = append(ids, num(r["id"]))
	}

	page1 := a.myRequests(student, "?page=1&size=2")
	if num(page1["total"]) != 3 || num(page1["size"]) != 2 {
		t.Fatalf("my pagination metadata wrong: %#v", page1)
	}
	items := listItems(t, page1)
	if len(items) != 2 || num(items[0]["id"]) != ids[2] || num(items[1]["id"]) != ids[1] {
		t.Fatalf("my sorting/pagination wrong: %#v", items)
	}
	page2 := a.myRequests(student, "?page=2&size=2")
	items2 := listItems(t, page2)
	if len(items2) != 1 || num(items2[0]["id"]) != ids[0] {
		t.Fatalf("second page wrong: %#v", items2)
	}

	// page < 1 is normalized, size < 1 becomes 10.
	normalized := a.myRequests(student, "?page=0&size=0")
	if num(normalized["page"]) != 1 || num(normalized["size"]) != 10 {
		t.Fatalf("pagination normalization wrong: %#v", normalized)
	}

	stateFiltered := a.myRequests(student, "?state=CANCELLED")
	if num(stateFiltered["total"]) != 0 {
		t.Fatalf("cancelled filter should be empty")
	}

	adminPage := a.expect(a.do(http.MethodGet, "/api/borrow-requests?page=1&size=2", admin, "", nil),
		http.StatusOK, "OK")
	adminItems := listItems(t, adminPage)
	if num(adminPage["total"]) != 3 || len(adminItems) != 2 || num(adminItems[0]["id"]) != ids[2] {
		t.Fatalf("admin sorting wrong: %#v", adminPage)
	}

	byEquipment := a.expect(a.do(http.MethodGet, "/api/borrow-requests?equipmentId=2", admin, "", nil),
		http.StatusOK, "OK")
	if num(byEquipment["total"]) != 3 {
		t.Fatalf("equipment filter wrong")
	}
	byUser := a.expect(a.do(http.MethodGet, "/api/borrow-requests?userId=1", admin, "", nil),
		http.StatusOK, "OK")
	if num(byUser["total"]) != 3 {
		t.Fatalf("user filter wrong")
	}

	// List filtering and the current-availability calculation.
	filtered := a.listEquipments(student, "?keyword=%E4%B8%87%E7%94%A8&status=AVAILABLE")
	items = listItems(t, filtered)
	if num(filtered["total"]) != 1 || len(items) != 1 || items[0]["name"] != "万用表" {
		t.Fatalf("keyword/status filter wrong: %#v", filtered)
	}
	category := a.listEquipments(student, "?category=%E4%BB%AA%E5%99%A8")
	if num(category["total"]) != 2 {
		t.Fatalf("category filter wrong: %#v", category)
	}
	none := a.listEquipments(student, "?keyword=%25")
	if num(none["total"]) != 0 {
		t.Fatalf("LIKE wildcard should be escaped, got %#v", none)
	}
}
