package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

const maxJSONBody = 1 << 20 // 1 MiB

type envelope struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
	TraceID string `json:"traceId"`
}

type apiError struct {
	Status  int
	Code    string
	Message string
	Err     error
}

func newAPIError(status int, code, message string) *apiError {
	return &apiError{Status: status, Code: code, Message: message}
}

func validationError(message string) *apiError {
	return newAPIError(http.StatusBadRequest, "VALIDATION_FAILED", message)
}

func invalidTimeRange(message string) *apiError {
	return newAPIError(http.StatusBadRequest, "INVALID_TIME_RANGE", message)
}

func unauthorized(message string) *apiError {
	if message == "" {
		message = "未登录或登录状态已失效"
	}
	return newAPIError(http.StatusUnauthorized, "UNAUTHORIZED", message)
}

func forbidden(message string) *apiError {
	if message == "" {
		message = "当前角色无权执行该操作"
	}
	return newAPIError(http.StatusForbidden, "FORBIDDEN", message)
}

func notOwner(message string) *apiError {
	if message == "" {
		message = "无权操作不属于自己的数据"
	}
	return newAPIError(http.StatusForbidden, "NOT_OWNER", message)
}

func notFound(message string) *apiError {
	if message == "" {
		message = "资源不存在"
	}
	return newAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", message)
}

func conflict(code, message string) *apiError {
	return newAPIError(http.StatusConflict, code, message)
}

func internalError(err error) *apiError {
	return &apiError{
		Status:  http.StatusInternalServerError,
		Code:    "INTERNAL_ERROR",
		Message: "服务器内部错误，请稍后重试",
		Err:     err,
	}
}

func writeEnvelope(w http.ResponseWriter, status int, traceID, code, message string, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(envelope{
		Code:    code,
		Message: message,
		Data:    data,
		TraceID: traceID,
	})
}

func writeSuccess(w http.ResponseWriter, status int, traceID string, data any) {
	writeEnvelope(w, status, traceID, "OK", "success", data)
}

// writeSuccessRaw is used for idempotent replays so the cached data is emitted
// byte-for-byte as it was returned the first time.
func writeSuccessRaw(w http.ResponseWriter, status int, traceID string, data json.RawMessage) {
	writeEnvelope(w, status, traceID, "OK", "success", data)
}

func writeAPIError(w http.ResponseWriter, traceID string, err *apiError) {
	if err == nil {
		err = internalError(errors.New("nil api error"))
	}
	if err.Status == 0 {
		err.Status = http.StatusInternalServerError
	}
	if err.Code == "" {
		err.Code = "INTERNAL_ERROR"
	}
	if err.Status == http.StatusInternalServerError {
		if err.Err != nil {
			log.Printf("trace=%s internal error: %v", traceID, err.Err)
		} else {
			log.Printf("trace=%s internal error: %s", traceID, err.Message)
		}
	}
	writeEnvelope(w, err.Status, traceID, err.Code, err.Message, nil)
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) *apiError {
	if r.Body == nil {
		return validationError("请求体不能为空")
	}
	body := http.MaxBytesReader(w, r.Body, maxJSONBody)
	dec := json.NewDecoder(body)
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return validationError("请求体不能为空")
		}
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return validationError("请求体过大")
		}
		return validationError("请求体不是合法的 JSON 或字段类型不正确")
	}

	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return validationError("请求体只能包含一个 JSON 对象")
	}
	return nil
}

func traceID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%016x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusWriter) WriteHeader(status int) {
	if w.wrote {
		return
	}
	w.status = status
	w.wrote = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController access the underlying writer.
func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func headerValue(r *http.Request, name string) string {
	return strings.TrimSpace(r.Header.Get(name))
}
