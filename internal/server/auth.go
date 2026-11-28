package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	passwordIterations = 120_000
	tokenTTL           = 2 * time.Hour
)

type authUser struct {
	ID       int64  `json:"sub"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

type tokenClaims struct {
	Sub      int64  `json:"sub"`
	Username string `json:"username"`
	Role     string `json:"role"`
	Iat      int64  `json:"iat"`
	Exp      int64  `json:"exp"`
	Jti      string `json:"jti"`
}

func pbkdf2SHA256(password, salt []byte, iterations, keyLen int) []byte {
	const hLen = sha256.Size
	blocks := (keyLen + hLen - 1) / hLen
	out := make([]byte, 0, blocks*hLen)

	for block := 1; block <= blocks; block++ {
		mac := hmac.New(sha256.New, password)
		_, _ = mac.Write(salt)
		var idx [4]byte
		binary.BigEndian.PutUint32(idx[:], uint32(block))
		_, _ = mac.Write(idx[:])
		u := mac.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)

		for i := 1; i < iterations; i++ {
			mac = hmac.New(sha256.New, password)
			_, _ = mac.Write(u)
			u = mac.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	derived := pbkdf2SHA256([]byte(password), salt, passwordIterations, 32)
	return fmt.Sprintf("pbkdf2_sha256$%d$%s$%s",
		passwordIterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(derived),
	), nil
}

func verifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2_sha256" {
		return false
	}
	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations < 10_000 || iterations > 1_000_000 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil || len(salt) < 8 {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(want) == 0 {
		return false
	}
	got := pbkdf2SHA256([]byte(password), salt, iterations, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

func loadOrCreateSecret(path string) ([]byte, error) {
	if env := strings.TrimSpace(os.Getenv("APP_SECRET")); env != "" {
		sum := sha256.Sum256([]byte(env))
		return sum[:], nil
	}
	if raw, err := os.ReadFile(path); err == nil {
		if len(raw) >= 32 {
			return raw, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	secret := make([]byte, 48)
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	encoded := make([]byte, hex.EncodedLen(len(secret)))
	hex.Encode(encoded, secret)
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		return nil, err
	}
	return encoded, nil
}

func issueToken(secret []byte, user authUser, now time.Time) (string, int64, error) {
	expiresIn := int64(tokenTTL / time.Second)
	claims := tokenClaims{
		Sub:      user.ID,
		Username: user.Username,
		Role:     user.Role,
		Iat:      now.Unix(),
		Exp:      now.Add(tokenTTL).Unix(),
		Jti:      traceID(),
	}
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", 0, err
	}
	payload := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signingInput := header + "." + payload
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(signingInput))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signingInput + "." + signature, expiresIn, nil
}

var errInvalidToken = errors.New("invalid token")

func parseToken(secret []byte, raw string, now time.Time) (authUser, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return authUser{}, errInvalidToken
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return authUser{}, errInvalidToken
	}
	var header struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil || header.Alg != "HS256" {
		return authUser{}, errInvalidToken
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(parts[0] + "." + parts[1]))
	wantSignature := mac.Sum(nil)
	gotSignature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(wantSignature, gotSignature) {
		return authUser{}, errInvalidToken
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return authUser{}, errInvalidToken
	}
	var claims tokenClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return authUser{}, errInvalidToken
	}
	if claims.Sub <= 0 || claims.Exp <= now.Unix() || claims.Iat > now.Add(2*time.Minute).Unix() {
		return authUser{}, errInvalidToken
	}
	if !validRole(claims.Role) || claims.Username == "" {
		return authUser{}, errInvalidToken
	}
	return authUser{ID: claims.Sub, Username: claims.Username, Role: claims.Role}, nil
}

func (s *Server) authenticateRequest(r *http.Request) (authUser, *apiError) {
	header := headerValue(r, "Authorization")
	if header == "" {
		return authUser{}, unauthorized("")
	}
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return authUser{}, unauthorized("Authorization 请求头格式应为 Bearer <accessToken>")
	}
	user, err := parseToken(s.secret, parts[1], s.now())
	if err != nil {
		return authUser{}, unauthorized("")
	}
	return user, nil
}
