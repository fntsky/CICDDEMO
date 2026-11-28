package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

type createEquipmentInput struct {
	Name          *string `json:"name"`
	Model         *string `json:"model"`
	Category      *string `json:"category"`
	TotalQuantity *int    `json:"totalQuantity"`
	Status        *string `json:"status"`
	Remark        *string `json:"remark"`
}

type updateEquipmentInput struct {
	Name          *string `json:"name"`
	Model         *string `json:"model"`
	Category      *string `json:"category"`
	TotalQuantity *int    `json:"totalQuantity"`
	Status        *string `json:"status"`
	Remark        *string `json:"remark"`
}

func requireManager(user authUser) *apiError {
	if !canManage(user.Role) {
		return forbidden("")
	}
	return nil
}

func (s *Server) handleCreateEquipment(w http.ResponseWriter, r *http.Request, trace string, user authUser) *apiError {
	if err := requireManager(user); err != nil {
		return err
	}
	key, err := idempotencyKey(r)
	if err != nil {
		return err
	}

	var input createEquipmentInput
	if err := decodeJSONBody(w, r, &input); err != nil {
		return err
	}
	name, model, category, total, status, remark, err := validateCreateEquipment(input)
	if err != nil {
		return err
	}
	hash, hashErr := canonicalHash("POST /api/equipments", input)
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
	nowNanos := now.UnixNano()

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

	var duplicateID int64
	dbErr = tx.QueryRowContext(ctx,
		`SELECT id FROM equipment WHERE name = ? AND model = ? LIMIT 1`, name, model).Scan(&duplicateID)
	if dbErr == nil {
		return conflict("DUPLICATE_EQUIPMENT", "同名同型号的设备已存在")
	}
	if !errors.Is(dbErr, sql.ErrNoRows) {
		return internalError(dbErr)
	}

	result, dbErr := tx.ExecContext(ctx, `
		INSERT INTO equipment
			(name, model, category, status, total_quantity, remark, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		name, model, category, status, total, remark, nowNanos, nowNanos)
	if dbErr != nil {
		if strings.Contains(dbErr.Error(), "UNIQUE constraint failed") {
			return conflict("DUPLICATE_EQUIPMENT", "同名同型号的设备已存在")
		}
		return internalError(dbErr)
	}
	id, dbErr := result.LastInsertId()
	if dbErr != nil {
		return internalError(dbErr)
	}

	dto := equipment{
		ID:                id,
		Name:              name,
		Model:             model,
		Category:          category,
		Status:            status,
		TotalQuantity:     total,
		AvailableQuantity: total,
		Remark:            remark,
		CreatedAt:         nowNanos,
		UpdatedAt:         nowNanos,
	}.DTO()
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

func validateCreateEquipment(input createEquipmentInput) (name, model, category string, total int, status, remark string, apiErr *apiError) {
	if input.Name == nil {
		apiErr = validationError("name 不能为空")
		return
	}
	name = *input.Name
	if apiErr = validateRequiredText(name, "name", 1, 64); apiErr != nil {
		return
	}
	if input.Model == nil {
		apiErr = validationError("model 不能为空")
		return
	}
	model = *input.Model
	if apiErr = validateRequiredText(model, "model", 1, 64); apiErr != nil {
		return
	}
	if input.Category != nil {
		category = *input.Category
	}
	if apiErr = validateRuneLength(category, "category", 0, 32); apiErr != nil {
		return
	}
	if input.TotalQuantity == nil {
		apiErr = validationError("totalQuantity 不能为空")
		return
	}
	total = *input.TotalQuantity
	if total < 1 || total > 999 {
		apiErr = validationError("totalQuantity 须为 1～999 的整数")
		return
	}
	status = equipmentAvailable
	if input.Status != nil {
		status = *input.Status
	}
	if status != equipmentAvailable && status != equipmentMaintenance {
		apiErr = validationError("新增设备的 status 只能是 AVAILABLE 或 MAINTENANCE")
		return
	}
	if input.Remark != nil {
		remark = *input.Remark
	}
	if apiErr = validateRuneLength(remark, "remark", 0, 255); apiErr != nil {
		return
	}
	return
}

func validateUpdateEquipment(input updateEquipmentInput) *apiError {
	if input.Name != nil {
		if err := validateRequiredText(*input.Name, "name", 1, 64); err != nil {
			return err
		}
	}
	if input.Model != nil {
		if err := validateRequiredText(*input.Model, "model", 1, 64); err != nil {
			return err
		}
	}
	if input.Category != nil {
		if err := validateRuneLength(*input.Category, "category", 0, 32); err != nil {
			return err
		}
	}
	if input.TotalQuantity != nil {
		if *input.TotalQuantity < 1 || *input.TotalQuantity > 999 {
			return validationError("totalQuantity 须为 1～999 的整数")
		}
	}
	if input.Status != nil && !validEquipmentStatus(*input.Status) {
		return validationError("status 只能是 AVAILABLE、MAINTENANCE 或 RETIRED")
	}
	if input.Remark != nil {
		if err := validateRuneLength(*input.Remark, "remark", 0, 255); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) handleUpdateEquipment(w http.ResponseWriter, r *http.Request, trace string, user authUser, id int64) *apiError {
	if err := requireManager(user); err != nil {
		return err
	}

	var input updateEquipmentInput
	if err := decodeJSONBody(w, r, &input); err != nil {
		return err
	}
	if err := validateUpdateEquipment(input); err != nil {
		return err
	}

	ctx := r.Context()
	tx, dbErr := s.db.BeginTx(ctx, nil)
	if dbErr != nil {
		return internalError(dbErr)
	}
	defer tx.Rollback()

	current, dbErr := scanEquipment(tx.QueryRowContext(ctx,
		`SELECT `+equipmentColumns+` FROM equipment e WHERE e.id = ?`, id))
	if errors.Is(dbErr, sql.ErrNoRows) {
		return notFound("设备不存在")
	}
	if dbErr != nil {
		return internalError(dbErr)
	}

	name := current.Name
	model := current.Model
	category := current.Category
	total := current.TotalQuantity
	status := current.Status
	remark := current.Remark
	if input.Name != nil {
		name = *input.Name
	}
	if input.Model != nil {
		model = *input.Model
	}
	if input.Category != nil {
		category = *input.Category
	}
	if input.TotalQuantity != nil {
		total = *input.TotalQuantity
	}
	if input.Status != nil {
		status = *input.Status
	}
	if input.Remark != nil {
		remark = *input.Remark
	}

	if name != current.Name || model != current.Model {
		var duplicateID int64
		dbErr = tx.QueryRowContext(ctx,
			`SELECT id FROM equipment WHERE name = ? AND model = ? AND id <> ? LIMIT 1`,
			name, model, id).Scan(&duplicateID)
		if dbErr == nil {
			return conflict("DUPLICATE_EQUIPMENT", "改后的名称与型号和已有设备重复")
		}
		if !errors.Is(dbErr, sql.ErrNoRows) {
			return internalError(dbErr)
		}
	}

	if status != current.Status {
		if current.Status == equipmentRetired {
			return conflict("INVALID_STATE_TRANSITION", "已报废设备不能恢复为其他状态")
		}
		if status == equipmentRetired {
			active, activeErr := activeRequestsExist(ctx, tx, id)
			if activeErr != nil {
				return internalError(activeErr)
			}
			if active {
				return conflict("ACTIVE_REQUESTS_EXIST", "存在有效申请时不能将设备转为 RETIRED")
			}
		}
	}

	if total < current.TotalQuantity {
		active, activeErr := activeRequestsExist(ctx, tx, id)
		if activeErr != nil {
			return internalError(activeErr)
		}
		if active {
			return conflict("QUANTITY_REDUCTION_NOT_ALLOWED", "存在有效申请时不能减少设备总数")
		}
	}

	now := s.now()
	nowNanos := now.UnixNano()
	_, dbErr = tx.ExecContext(ctx, `
		UPDATE equipment
		SET name = ?, model = ?, category = ?, status = ?, total_quantity = ?,
		    remark = ?, updated_at = ?
		WHERE id = ?`,
		name, model, category, status, total, remark, nowNanos, id)
	if dbErr != nil {
		if strings.Contains(dbErr.Error(), "UNIQUE constraint failed") {
			return conflict("DUPLICATE_EQUIPMENT", "改后的名称与型号和已有设备重复")
		}
		return internalError(dbErr)
	}

	occupied, dbErr := queryOccupied(ctx, tx, id, nowNanos, nowNanos+1)
	if dbErr != nil {
		return internalError(dbErr)
	}
	available := total - int(occupied)
	if available < 0 {
		available = 0
	}

	updated := equipment{
		ID:                id,
		Name:              name,
		Model:             model,
		Category:          category,
		Status:            status,
		TotalQuantity:     total,
		AvailableQuantity: available,
		Remark:            remark,
		CreatedAt:         current.CreatedAt,
		UpdatedAt:         nowNanos,
	}
	if dbErr := tx.Commit(); dbErr != nil {
		return internalError(dbErr)
	}
	writeSuccess(w, http.StatusOK, trace, updated.DTO())
	return nil
}

func (s *Server) handleListEquipments(w http.ResponseWriter, r *http.Request, trace string, _ authUser) *apiError {
	q := r.URL.Query()
	p, pErr := parsePagination(q)
	if pErr != nil {
		return pErr
	}

	keyword := ""
	if raw, ok := queryPresent(q, "keyword"); ok {
		keyword = raw
		if runeCount(keyword) > 64 {
			return validationError("keyword 长度不能超过 64 字")
		}
	}
	status := ""
	if raw, ok := queryPresent(q, "status"); ok && raw != "" {
		if !validEquipmentStatus(raw) {
			return validationError("status 只能是 AVAILABLE、MAINTENANCE 或 RETIRED")
		}
		status = raw
	}
	category := ""
	if raw, ok := queryPresent(q, "category"); ok {
		category = raw
	}

	var (
		windowStart int64
		windowEnd   int64
	)
	startRaw, startOK := queryPresent(q, "startTime")
	endRaw, endOK := queryPresent(q, "endTime")
	if startOK != endOK {
		return invalidTimeRange("startTime 与 endTime 必须成对出现")
	}
	if startOK {
		startTime, ok := parseISOTime(startRaw)
		if !ok {
			return validationError("startTime 必须是带偏移的 ISO-8601 时间")
		}
		endTime, ok := parseISOTime(endRaw)
		if !ok {
			return validationError("endTime 必须是带偏移的 ISO-8601 时间")
		}
		if !endTime.After(startTime) {
			return invalidTimeRange("endTime 必须晚于 startTime")
		}
		windowStart = startTime.UnixNano()
		windowEnd = endTime.UnixNano()
	} else {
		now := s.now().UnixNano()
		windowStart = now
		windowEnd = now + 1
	}

	where := make([]string, 0, 3)
	args := make([]any, 0, 5)
	if keyword != "" {
		like := "%" + escapeLike(keyword) + "%"
		where = append(where, `(e.name LIKE ? ESCAPE '\' OR e.model LIKE ? ESCAPE '\')`)
		args = append(args, like, like)
	}
	if status != "" {
		where = append(where, `e.status = ?`)
		args = append(args, status)
	}
	if category != "" {
		where = append(where, `e.category = ?`)
		args = append(args, category)
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}

	ctx := r.Context()
	var total int64
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM equipment e`+whereSQL, args...).Scan(&total); err != nil {
		return internalError(err)
	}

	listArgs := []any{windowEnd, windowStart}
	listArgs = append(listArgs, args...)
	listArgs = append(listArgs, p.Size, safeOffset(p.Page, p.Size))
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+equipmentColumns+`,
			COALESCE((
				SELECT SUM(br.quantity)
				FROM borrow_requests br
				WHERE br.equipment_id = e.id
				  AND br.state IN `+activeStateSQL+`
				  AND br.start_at < ?
				  AND br.end_at > ?
			), 0)
		FROM equipment e`+whereSQL+`
		ORDER BY e.id ASC
		LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return internalError(err)
	}
	defer rows.Close()

	list := make([]equipmentDTO, 0, p.Size)
	for rows.Next() {
		e, scanErr := scanEquipmentWithOccupied(rows)
		if scanErr != nil {
			return internalError(scanErr)
		}
		list = append(list, e.DTO())
	}
	if err := rows.Err(); err != nil {
		return internalError(err)
	}

	writeSuccess(w, http.StatusOK, trace, pageResult{
		List:  list,
		Total: total,
		Page:  p.Page,
		Size:  p.Size,
	})
	return nil
}
