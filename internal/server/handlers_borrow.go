package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type createBorrowInput struct {
	EquipmentID *int64  `json:"equipmentId"`
	Quantity    *int    `json:"quantity"`
	StartTime   *string `json:"startTime"`
	EndTime     *string `json:"endTime"`
	Purpose     *string `json:"purpose"`
}

type validatedBorrowInput struct {
	equipmentID int64
	quantity    int
	start       time.Time
	end         time.Time
	purpose     string
}

func (s *Server) handleCreateBorrowRequest(w http.ResponseWriter, r *http.Request, trace string, user authUser) *apiError {
	key, err := idempotencyKey(r)
	if err != nil {
		return err
	}

	var input createBorrowInput
	if err := decodeJSONBody(w, r, &input); err != nil {
		return err
	}
	parsed, err := validateBorrowInputBasics(input)
	if err != nil {
		return err
	}
	hash, hashErr := canonicalHash("POST /api/borrow-requests", input)
	if hashErr != nil {
		return internalError(hashErr)
	}

	ctx := r.Context()
	tx, dbErr := s.db.BeginTx(ctx, nil)
	if dbErr != nil {
		return internalError(dbErr)
	}
	defer tx.Rollback()

	now := s.now()

	rec, dbErr := loadIdempotency(ctx, tx, user.ID, key, now)
	if dbErr != nil {
		return internalError(dbErr)
	}
	if rec != nil {
		if rec.RequestHash != hash {
			return conflict("IDEMPOTENCY_KEY_CONFLICT", "同一 Idempotency-Key 对应的请求体与首次请求不一致")
		}
		writeSuccessRaw(w, http.StatusOK, trace, json.RawMessage(rec.DataJSON))
		return nil
	}

	// Time-dependent validation happens after an idempotent replay lookup so an
	// earlier successful request can still be replayed within the 24h window.
	if err := validateBorrowWindow(parsed, now); err != nil {
		return err
	}

	equipmentRow, dbErr := scanEquipment(tx.QueryRowContext(ctx,
		`SELECT `+equipmentColumns+` FROM equipment e WHERE e.id = ?`, parsed.equipmentID))
	if errors.Is(dbErr, sql.ErrNoRows) {
		return notFound("设备不存在")
	}
	if dbErr != nil {
		return internalError(dbErr)
	}
	if parsed.quantity > equipmentRow.TotalQuantity {
		return validationError(fmt.Sprintf("quantity 不能超过设备总数 %d", equipmentRow.TotalQuantity))
	}
	if equipmentRow.Status != equipmentAvailable {
		return conflict("EQUIPMENT_UNAVAILABLE", "设备当前处于维修中或已报废状态，不能申请借用")
	}

	occupied, dbErr := queryOccupied(ctx, tx, parsed.equipmentID, parsed.start.UnixNano(), parsed.end.UnixNano())
	if dbErr != nil {
		return internalError(dbErr)
	}
	available := int64(equipmentRow.TotalQuantity) - occupied
	if available < int64(parsed.quantity) {
		if available < 0 {
			available = 0
		}
		return conflict("INSUFFICIENT_AVAILABILITY",
			fmt.Sprintf("该时段可用数量为 %d，本次申请 %d 台", available, parsed.quantity))
	}

	nowNanos := now.UnixNano()
	result, dbErr := tx.ExecContext(ctx, `
		INSERT INTO borrow_requests
			(equipment_id, equipment_name, equipment_model, user_id, username,
			 quantity, start_at, end_at, purpose, state, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'PENDING', ?, ?)`,
		equipmentRow.ID, equipmentRow.Name, equipmentRow.Model, user.ID, user.Username,
		parsed.quantity, parsed.start.UnixNano(), parsed.end.UnixNano(), parsed.purpose,
		nowNanos, nowNanos)
	if dbErr != nil {
		return internalError(dbErr)
	}
	requestID, dbErr := result.LastInsertId()
	if dbErr != nil {
		return internalError(dbErr)
	}

	created := borrowRequest{
		ID:             requestID,
		EquipmentID:    equipmentRow.ID,
		EquipmentName:  equipmentRow.Name,
		EquipmentModel: equipmentRow.Model,
		UserID:         user.ID,
		Username:       user.Username,
		Quantity:       parsed.quantity,
		StartAt:        parsed.start.UnixNano(),
		EndAt:          parsed.end.UnixNano(),
		Purpose:        parsed.purpose,
		State:          statePending,
		CreatedAt:      nowNanos,
		UpdatedAt:      nowNanos,
	}
	dto := created.DTO(now)
	dataJSON, marshalErr := json.Marshal(dto)
	if marshalErr != nil {
		return internalError(marshalErr)
	}
	if dbErr := saveIdempotency(ctx, tx, user.ID, key, hash, dataJSON, now); dbErr != nil {
		return internalError(dbErr)
	}
	if dbErr := tx.Commit(); dbErr != nil {
		return internalError(dbErr)
	}

	writeSuccessRaw(w, http.StatusCreated, trace, dataJSON)
	return nil
}

func validateBorrowInputBasics(input createBorrowInput) (validatedBorrowInput, *apiError) {
	var out validatedBorrowInput
	if input.EquipmentID == nil || *input.EquipmentID <= 0 {
		return out, validationError("equipmentId 必须是正整数")
	}
	out.equipmentID = *input.EquipmentID

	out.quantity = 1
	if input.Quantity != nil {
		out.quantity = *input.Quantity
	}
	if out.quantity < 1 {
		return out, validationError("quantity 必须是 1 以上的整数")
	}
	if input.StartTime == nil || strings.TrimSpace(*input.StartTime) == "" {
		return out, validationError("startTime 不能为空")
	}
	if input.EndTime == nil || strings.TrimSpace(*input.EndTime) == "" {
		return out, validationError("endTime 不能为空")
	}
	start, ok := parseISOTime(*input.StartTime)
	if !ok {
		return out, validationError("startTime 必须是带偏移的 ISO-8601 时间")
	}
	end, ok := parseISOTime(*input.EndTime)
	if !ok {
		return out, validationError("endTime 必须是带偏移的 ISO-8601 时间")
	}
	out.start = start
	out.end = end

	if input.Purpose == nil {
		return out, validationError("purpose 不能为空")
	}
	out.purpose = *input.Purpose
	if err := validateRequiredText(out.purpose, "purpose", 1, 200); err != nil {
		return out, err
	}
	return out, nil
}

func validateBorrowWindow(input validatedBorrowInput, now time.Time) *apiError {
	if !input.end.After(input.start) {
		return invalidTimeRange("endTime 必须晚于 startTime")
	}
	if input.start.Before(now.Add(-5 * time.Minute)) {
		return invalidTimeRange("startTime 不得早于当前时间 5 分钟之前")
	}
	if input.end.Sub(input.start) > 7*24*time.Hour {
		return invalidTimeRange("单次借用跨度不能超过 7 天")
	}
	return nil
}

type borrowFilter struct {
	userID      *int64
	equipmentID *int64
	state       string
}

func (s *Server) listBorrowRequests(ctx context.Context, filter borrowFilter, p pagination) ([]borrowRequestDTO, int64, error) {
	where := make([]string, 0, 3)
	args := make([]any, 0, 3)
	if filter.userID != nil {
		where = append(where, "br.user_id = ?")
		args = append(args, *filter.userID)
	}
	if filter.equipmentID != nil {
		where = append(where, "br.equipment_id = ?")
		args = append(args, *filter.equipmentID)
	}
	if filter.state != "" {
		where = append(where, "br.state = ?")
		args = append(args, filter.state)
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}

	var total int64
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM borrow_requests br`+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listArgs := append(append([]any{}, args...), p.Size, safeOffset(p.Page, p.Size))
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+borrowColumns+`
		FROM borrow_requests br`+whereSQL+`
		ORDER BY br.created_at DESC, br.id DESC
		LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	now := s.now()
	list := make([]borrowRequestDTO, 0, p.Size)
	for rows.Next() {
		item, scanErr := scanBorrowRequest(rows)
		if scanErr != nil {
			return nil, 0, scanErr
		}
		list = append(list, item.DTO(now))
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (s *Server) handleMyBorrowRequests(w http.ResponseWriter, r *http.Request, trace string, user authUser) *apiError {
	q := r.URL.Query()
	p, err := parsePagination(q)
	if err != nil {
		return err
	}
	state := ""
	if raw, ok := queryPresent(q, "state"); ok && raw != "" {
		if !validState(raw) {
			return validationError("state 不在允许的枚举值中")
		}
		state = raw
	}
	list, total, dbErr := s.listBorrowRequests(r.Context(), borrowFilter{
		userID: &user.ID,
		state:  state,
	}, p)
	if dbErr != nil {
		return internalError(dbErr)
	}
	writeSuccess(w, http.StatusOK, trace, pageResult{
		List:  list,
		Total: total,
		Page:  p.Page,
		Size:  p.Size,
	})
	return nil
}

func (s *Server) handleAdminListBorrowRequests(w http.ResponseWriter, r *http.Request, trace string, user authUser) *apiError {
	if err := requireManager(user); err != nil {
		return err
	}
	q := r.URL.Query()
	p, err := parsePagination(q)
	if err != nil {
		return err
	}
	state := ""
	if raw, ok := queryPresent(q, "state"); ok && raw != "" {
		if !validState(raw) {
			return validationError("state 不在允许的枚举值中")
		}
		state = raw
	}
	equipmentID, hasEquipment, err := parseOptionalPositiveInt64(q, "equipmentId")
	if err != nil {
		return err
	}
	userID, hasUser, err := parseOptionalPositiveInt64(q, "userId")
	if err != nil {
		return err
	}

	filter := borrowFilter{state: state}
	if hasEquipment {
		filter.equipmentID = &equipmentID
	}
	if hasUser {
		filter.userID = &userID
	}
	list, total, dbErr := s.listBorrowRequests(r.Context(), filter, p)
	if dbErr != nil {
		return internalError(dbErr)
	}
	writeSuccess(w, http.StatusOK, trace, pageResult{
		List:  list,
		Total: total,
		Page:  p.Page,
		Size:  p.Size,
	})
	return nil
}

func getBorrowRequest(ctx context.Context, q rowQueryer, id int64) (borrowRequest, error) {
	return scanBorrowRequest(q.QueryRowContext(ctx, `
		SELECT `+borrowColumns+`
		FROM borrow_requests br
		WHERE br.id = ?`, id))
}

func (s *Server) handleBorrowRequestDetail(w http.ResponseWriter, r *http.Request, trace string, user authUser, id int64) *apiError {
	item, err := getBorrowRequest(r.Context(), s.db, id)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound("申请不存在")
	}
	if err != nil {
		return internalError(err)
	}
	if item.UserID != user.ID && !canManage(user.Role) {
		return notOwner("只能查看自己的借用申请")
	}
	writeSuccess(w, http.StatusOK, trace, item.DTO(s.now()))
	return nil
}

func (s *Server) handleCancelBorrowRequest(w http.ResponseWriter, r *http.Request, trace string, user authUser, id int64) *apiError {
	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return internalError(err)
	}
	defer tx.Rollback()

	item, dbErr := getBorrowRequest(ctx, tx, id)
	if errors.Is(dbErr, sql.ErrNoRows) {
		return notFound("申请不存在")
	}
	if dbErr != nil {
		return internalError(dbErr)
	}
	if item.UserID != user.ID && !canManage(user.Role) {
		return notOwner("只能取消自己的借用申请")
	}
	if item.State != statePending && item.State != stateApproved {
		return conflict("INVALID_STATE_TRANSITION", "当前状态不允许取消申请")
	}

	now := s.now()
	nowNanos := now.UnixNano()
	if _, dbErr := tx.ExecContext(ctx, `
		UPDATE borrow_requests
		SET state = 'CANCELLED', updated_at = ?
		WHERE id = ?`, nowNanos, id); dbErr != nil {
		return internalError(dbErr)
	}
	if dbErr := tx.Commit(); dbErr != nil {
		return internalError(dbErr)
	}

	item.State = stateCancelled
	item.UpdatedAt = nowNanos
	writeSuccess(w, http.StatusOK, trace, item.DTO(now))
	return nil
}

type reviewInput struct {
	Decision *string `json:"decision"`
	Reason   *string `json:"reason"`
}

func (s *Server) handleReviewBorrowRequest(w http.ResponseWriter, r *http.Request, trace string, user authUser, id int64) *apiError {
	if err := requireManager(user); err != nil {
		return err
	}

	var input reviewInput
	if err := decodeJSONBody(w, r, &input); err != nil {
		return err
	}
	if input.Decision == nil {
		return validationError("decision 不能为空")
	}
	decision := *input.Decision
	if decision != stateApproved && decision != stateRejected {
		return validationError("decision 只能是 APPROVED 或 REJECTED")
	}
	reason := ""
	if decision == stateRejected {
		if input.Reason == nil {
			return validationError("驳回申请时必须填写 reason")
		}
		reason = *input.Reason
		if err := validateRequiredText(reason, "reason", 1, 200); err != nil {
			return err
		}
	}

	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return internalError(err)
	}
	defer tx.Rollback()

	item, dbErr := getBorrowRequest(ctx, tx, id)
	if errors.Is(dbErr, sql.ErrNoRows) {
		return notFound("申请不存在")
	}
	if dbErr != nil {
		return internalError(dbErr)
	}
	if item.UserID == user.ID {
		return newAPIError(http.StatusForbidden, "SELF_APPROVAL_FORBIDDEN", "不能审批自己提交的申请")
	}
	if item.State != statePending {
		return conflict("INVALID_STATE_TRANSITION", "只有 PENDING 状态的申请可以审批")
	}

	now := s.now()
	nowNanos := now.UnixNano()
	var rejectReason any
	if decision == stateRejected {
		rejectReason = reason
	}
	if _, dbErr := tx.ExecContext(ctx, `
		UPDATE borrow_requests
		SET state = ?, reviewer_id = ?, reviewer_name = ?, review_at = ?,
		    reject_reason = ?, updated_at = ?
		WHERE id = ?`,
		decision, user.ID, user.Username, nowNanos, rejectReason, nowNanos, id); dbErr != nil {
		return internalError(dbErr)
	}
	if dbErr := tx.Commit(); dbErr != nil {
		return internalError(dbErr)
	}

	item.State = decision
	item.ReviewerID = sql.NullInt64{Int64: user.ID, Valid: true}
	item.ReviewerName = sql.NullString{String: user.Username, Valid: true}
	item.ReviewAt = sql.NullInt64{Int64: nowNanos, Valid: true}
	item.UpdatedAt = nowNanos
	if decision == stateRejected {
		item.RejectReason = sql.NullString{String: reason, Valid: true}
	} else {
		item.RejectReason = sql.NullString{}
	}
	writeSuccess(w, http.StatusOK, trace, item.DTO(now))
	return nil
}

func (s *Server) transitionBorrowRequest(ctx context.Context, w http.ResponseWriter, trace string, id int64, action string) *apiError {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return internalError(err)
	}
	defer tx.Rollback()

	item, dbErr := getBorrowRequest(ctx, tx, id)
	if errors.Is(dbErr, sql.ErrNoRows) {
		return notFound("申请不存在")
	}
	if dbErr != nil {
		return internalError(dbErr)
	}

	now := s.now()
	nowNanos := now.UnixNano()

	var (
		newState string
		column   string
	)
	switch action {
	case "pickup":
		if item.State != stateApproved {
			return conflict("INVALID_STATE_TRANSITION", "只有 APPROVED 状态的申请可以领取")
		}
		newState = stateBorrowed
		column = "pickup_at"
	case "return":
		if item.State != stateBorrowed {
			return conflict("INVALID_STATE_TRANSITION", "只有 BORROWED 状态的申请可以归还")
		}
		newState = stateReturned
		column = "return_at"
	default:
		return internalError(fmt.Errorf("unknown transition action %q", action))
	}

	query := fmt.Sprintf(`
		UPDATE borrow_requests
		SET state = ?, %s = ?, updated_at = ?
		WHERE id = ?`, column)
	if _, dbErr := tx.ExecContext(ctx, query, newState, nowNanos, nowNanos, id); dbErr != nil {
		return internalError(dbErr)
	}
	if dbErr := tx.Commit(); dbErr != nil {
		return internalError(dbErr)
	}

	item.State = newState
	item.UpdatedAt = nowNanos
	if action == "pickup" {
		item.PickupAt = sql.NullInt64{Int64: nowNanos, Valid: true}
	} else {
		item.ReturnAt = sql.NullInt64{Int64: nowNanos, Valid: true}
	}
	writeSuccess(w, http.StatusOK, trace, item.DTO(now))
	return nil
}

func (s *Server) handlePickupBorrowRequest(w http.ResponseWriter, r *http.Request, trace string, user authUser, id int64) *apiError {
	if err := requireManager(user); err != nil {
		return err
	}
	return s.transitionBorrowRequest(r.Context(), w, trace, id, "pickup")
}

func (s *Server) handleReturnBorrowRequest(w http.ResponseWriter, r *http.Request, trace string, user authUser, id int64) *apiError {
	if err := requireManager(user); err != nil {
		return err
	}
	return s.transitionBorrowRequest(r.Context(), w, trace, id, "return")
}
