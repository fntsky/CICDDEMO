package server

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
)

type loginInput struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request, trace string) *apiError {
	var input loginInput
	if err := decodeJSONBody(w, r, &input); err != nil {
		return err
	}
	if len(strings.TrimSpace(input.Username)) == 0 {
		return validationError("username 不能为空")
	}
	if err := validateRuneLength(input.Username, "username", 4, 32); err != nil {
		return err
	}
	if len(input.Password) == 0 {
		return validationError("password 不能为空")
	}
	if err := validateRuneLength(input.Password, "password", 6, 64); err != nil {
		return err
	}

	var (
		userID int64
		hash   string
		role   string
	)
	err := s.db.QueryRowContext(r.Context(), `
		SELECT id, password_hash, role
		FROM users
		WHERE username = ?`, input.Username).Scan(&userID, &hash, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return unauthorized("用户名或密码错误")
	}
	if err != nil {
		return internalError(err)
	}
	if !verifyPassword(hash, input.Password) {
		return unauthorized("用户名或密码错误")
	}
	if !validRole(role) {
		return internalError(errors.New("user has invalid role"))
	}

	token, expiresIn, err := issueToken(s.secret, authUser{
		ID:       userID,
		Username: input.Username,
		Role:     role,
	}, s.now())
	if err != nil {
		return internalError(err)
	}

	writeSuccess(w, http.StatusOK, trace, map[string]any{
		"accessToken": token,
		"tokenType":   "Bearer",
		"expiresIn":   expiresIn,
	})
	return nil
}
