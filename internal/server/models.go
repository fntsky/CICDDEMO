package server

import (
	"database/sql"
	"time"
)

var displayLocation = time.FixedZone("CST", 8*60*60)

const nanosecondsPerDay int64 = int64(24 * time.Hour)

type equipment struct {
	ID                int64
	Name              string
	Model             string
	Category          string
	Status            string
	TotalQuantity     int
	AvailableQuantity int
	Remark            string
	CreatedAt         int64
	UpdatedAt         int64
}

type equipmentDTO struct {
	ID                int64  `json:"id"`
	Name              string `json:"name"`
	Model             string `json:"model"`
	Category          string `json:"category"`
	Status            string `json:"status"`
	TotalQuantity     int    `json:"totalQuantity"`
	AvailableQuantity int    `json:"availableQuantity"`
	Remark            string `json:"remark"`
	CreatedAt         string `json:"createdAt"`
	UpdatedAt         string `json:"updatedAt"`
}

func (e equipment) DTO() equipmentDTO {
	return equipmentDTO{
		ID:                e.ID,
		Name:              e.Name,
		Model:             e.Model,
		Category:          e.Category,
		Status:            e.Status,
		TotalQuantity:     e.TotalQuantity,
		AvailableQuantity: e.AvailableQuantity,
		Remark:            e.Remark,
		CreatedAt:         formatTime(e.CreatedAt),
		UpdatedAt:         formatTime(e.UpdatedAt),
	}
}

type borrowRequest struct {
	ID             int64
	EquipmentID    int64
	EquipmentName  string
	EquipmentModel string
	UserID         int64
	Username       string
	Quantity       int
	StartAt        int64
	EndAt          int64
	Purpose        string
	State          string
	ReviewerID     sql.NullInt64
	ReviewerName   sql.NullString
	ReviewAt       sql.NullInt64
	RejectReason   sql.NullString
	PickupAt       sql.NullInt64
	ReturnAt       sql.NullInt64
	CreatedAt      int64
	UpdatedAt      int64
}

type borrowRequestDTO struct {
	ID             int64   `json:"id"`
	EquipmentID    int64   `json:"equipmentId"`
	EquipmentName  string  `json:"equipmentName"`
	EquipmentModel string  `json:"equipmentModel"`
	UserID         int64   `json:"userId"`
	Username       string  `json:"username"`
	Quantity       int     `json:"quantity"`
	StartTime      string  `json:"startTime"`
	EndTime        string  `json:"endTime"`
	Purpose        string  `json:"purpose"`
	State          string  `json:"state"`
	ReviewerID     *int64  `json:"reviewerId"`
	ReviewerName   *string `json:"reviewerName"`
	ReviewTime     *string `json:"reviewTime"`
	RejectReason   *string `json:"rejectReason"`
	PickupTime     *string `json:"pickupTime"`
	ReturnTime     *string `json:"returnTime"`
	Overdue        bool    `json:"overdue"`
	OverdueDays    int     `json:"overdueDays"`
	CreatedAt      string  `json:"createdAt"`
	UpdatedAt      string  `json:"updatedAt"`
}

func (b borrowRequest) DTO(now time.Time) borrowRequestDTO {
	dto := borrowRequestDTO{
		ID:             b.ID,
		EquipmentID:    b.EquipmentID,
		EquipmentName:  b.EquipmentName,
		EquipmentModel: b.EquipmentModel,
		UserID:         b.UserID,
		Username:       b.Username,
		Quantity:       b.Quantity,
		StartTime:      formatTime(b.StartAt),
		EndTime:        formatTime(b.EndAt),
		Purpose:        b.Purpose,
		State:          b.State,
		CreatedAt:      formatTime(b.CreatedAt),
		UpdatedAt:      formatTime(b.UpdatedAt),
	}
	if b.ReviewerID.Valid {
		v := b.ReviewerID.Int64
		dto.ReviewerID = &v
	}
	if b.ReviewerName.Valid {
		v := b.ReviewerName.String
		dto.ReviewerName = &v
	}
	if b.ReviewAt.Valid {
		v := formatTime(b.ReviewAt.Int64)
		dto.ReviewTime = &v
	}
	if b.State == stateRejected && b.RejectReason.Valid {
		v := b.RejectReason.String
		dto.RejectReason = &v
	}
	if b.PickupAt.Valid {
		v := formatTime(b.PickupAt.Int64)
		dto.PickupTime = &v
	}
	if b.ReturnAt.Valid {
		v := formatTime(b.ReturnAt.Int64)
		dto.ReturnTime = &v
	}
	dto.Overdue, dto.OverdueDays = overdueInfo(b.State, b.EndAt, b.ReturnAt, now)
	return dto
}

func overdueInfo(state string, endAt int64, returnAt sql.NullInt64, now time.Time) (bool, int) {
	switch state {
	case stateBorrowed:
		delta := now.UnixNano() - endAt
		if delta > 0 {
			return true, ceilDays(delta)
		}
	case stateReturned:
		if returnAt.Valid && returnAt.Int64 > endAt {
			return true, ceilDays(returnAt.Int64 - endAt)
		}
	}
	return false, 0
}

func ceilDays(nanoseconds int64) int {
	if nanoseconds <= 0 {
		return 0
	}
	return int((nanoseconds + nanosecondsPerDay - 1) / nanosecondsPerDay)
}

func formatTime(nanoseconds int64) string {
	return time.Unix(0, nanoseconds).In(displayLocation).Format(time.RFC3339Nano)
}

type pageResult struct {
	List  any   `json:"list"`
	Total int64 `json:"total"`
	Page  int   `json:"page"`
	Size  int   `json:"size"`
}
