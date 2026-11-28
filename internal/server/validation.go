package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	statePending   = "PENDING"
	stateApproved  = "APPROVED"
	stateBorrowed  = "BORROWED"
	stateReturned  = "RETURNED"
	stateRejected  = "REJECTED"
	stateCancelled = "CANCELLED"

	equipmentAvailable   = "AVAILABLE"
	equipmentMaintenance = "MAINTENANCE"
	equipmentRetired     = "RETIRED"

	roleStudent        = "STUDENT"
	roleEquipmentAdmin = "EQUIPMENT_ADMIN"
	roleAdmin          = "ADMIN"
)

var validStates = map[string]bool{
	statePending:   true,
	stateApproved:  true,
	stateBorrowed:  true,
	stateReturned:  true,
	stateRejected:  true,
	stateCancelled: true,
}

var validEquipmentStatuses = map[string]bool{
	equipmentAvailable:   true,
	equipmentMaintenance: true,
	equipmentRetired:     true,
}

var validRoles = map[string]bool{
	roleStudent:        true,
	roleEquipmentAdmin: true,
	roleAdmin:          true,
}

func runeCount(s string) int {
	return utf8.RuneCountInString(s)
}

func validateRuneLength(value, field string, min, max int) *apiError {
	n := runeCount(value)
	if n < min || n > max {
		if min == 0 {
			return validationError(fmt.Sprintf("%s长度须为 0～%d 字", field, max))
		}
		return validationError(fmt.Sprintf("%s长度须为 %d～%d 字", field, min, max))
	}
	return nil
}

func validateRequiredText(value, field string, min, max int) *apiError {
	if strings.TrimSpace(value) == "" {
		return validationError(fmt.Sprintf("%s不能为空", field))
	}
	return validateRuneLength(value, field, min, max)
}

func validEquipmentStatus(s string) bool {
	return validEquipmentStatuses[s]
}

func validState(s string) bool {
	return validStates[s]
}

func validRole(s string) bool {
	return validRoles[s]
}

func canManage(role string) bool {
	return role == roleEquipmentAdmin || role == roleAdmin
}

// parseISOTime accepts only an ISO-8601 instant with an explicit numeric
// offset or Z. Plain dates and space-separated timestamps are rejected.
func parseISOTime(raw string) (time.Time, bool) {
	if strings.TrimSpace(raw) != raw || raw == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, false
	}
	// RFC3339 already requires an offset. Reject a date-only value explicitly
	// for clarity and future-proofing.
	if len(raw) < len("2006-01-02T15:04:05Z") {
		return time.Time{}, false
	}
	return t, true
}

type pagination struct {
	Page int
	Size int
}

func parsePagination(q url.Values) (pagination, *apiError) {
	p := pagination{Page: 1, Size: 10}

	if raw, ok := queryPresent(q, "page"); ok {
		v, err := strconv.Atoi(raw)
		if err != nil {
			return p, validationError("page 必须是整数")
		}
		if v < 1 {
			v = 1
		}
		p.Page = v
	}

	if raw, ok := queryPresent(q, "size"); ok {
		v, err := strconv.Atoi(raw)
		if err != nil {
			return p, validationError("size 必须是整数")
		}
		switch {
		case v < 1:
			v = 10
		case v > 50:
			v = 50
		}
		p.Size = v
	}
	return p, nil
}

func queryPresent(q url.Values, key string) (string, bool) {
	values, ok := q[key]
	if !ok || len(values) == 0 {
		return "", false
	}
	return values[0], true
}

func parseOptionalPositiveInt64(q url.Values, key string) (int64, bool, *apiError) {
	raw, ok := queryPresent(q, key)
	if !ok || raw == "" {
		return 0, false, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return 0, false, validationError(fmt.Sprintf("%s 必须是正整数", key))
	}
	return v, true, nil
}

func parseRequiredPositiveInt64(raw, field string) (int64, *apiError) {
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return 0, notFound("资源不存在")
	}
	return v, nil
}

func canonicalHash(operation string, value any) (string, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, _ = h.Write([]byte(operation))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write(body)
	return hex.EncodeToString(h.Sum(nil)), nil
}

func idempotencyKey(r *http.Request) (string, *apiError) {
	key := headerValue(r, "Idempotency-Key")
	if key == "" {
		return "", newAPIError(http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED", "创建类请求必须携带 Idempotency-Key 请求头")
	}
	if len(key) > 255 {
		return "", validationError("Idempotency-Key 长度不能超过 255")
	}
	return key, nil
}

func escapeLike(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(s)
}

func safeOffset(page, size int) int64 {
	if page < 1 {
		page = 1
	}
	// Prevent integer overflow for absurd page values. SQLite can return an
	// empty page at this offset without draining resources.
	const maxOffset = int64(1 << 62)
	if int64(page-1) > maxOffset/int64(size) {
		return maxOffset
	}
	return int64(page-1) * int64(size)
}
