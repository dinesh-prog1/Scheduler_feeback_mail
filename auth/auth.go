package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"schedulaer_employee/models"
)

type TokenService interface {
	GenerateToken(user *models.AdminUser, expirationTime time.Duration) (string, error)
	ValidateToken(tokenString string) (*models.JWTClaims, error)
}

type authService struct {
	jwtSecret string
}

func New(jwtSecret string) TokenService {
	return &authService{jwtSecret: jwtSecret}
}

// GenerateToken creates a JWT token
func (a *authService) GenerateToken(user *models.AdminUser, expirationTime time.Duration) (string, error) {
	// Header
	header := map[string]string{
		"alg": "HS256",
		"typ": "JWT",
	}

	now := time.Now()

	// ✅ Minimal & correct payload
	payload := map[string]interface{}{
		"user_id": user.ID,
		"email":   user.Email,
		"role":    user.Role,
		"iat":     now.Unix(),
		"exp":     now.Add(expirationTime).Unix(),
	}

	headerJSON, _ := json.Marshal(header)
	payloadJSON, _ := json.Marshal(payload)

	headerB64 := base64.RawURLEncoding.EncodeToString(headerJSON)
	payloadB64 := base64.RawURLEncoding.EncodeToString(payloadJSON)

	message := headerB64 + "." + payloadB64
	signature := a.createSignature(message)

	return message + "." + signature, nil
}

// ValidateToken verifies JWT and returns claims
func (a *authService) ValidateToken(tokenString string) (*models.JWTClaims, error) {
	parts := strings.Split(tokenString, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("invalid token format")
	}

	message := parts[0] + "." + parts[1]
	expectedSignature := a.createSignature(message)

	if !hmac.Equal([]byte(parts[2]), []byte(expectedSignature)) {
		return nil, fmt.Errorf("invalid token signature")
	}

	payloadJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("invalid payload encoding")
	}

	var claims map[string]interface{}
	if err := json.Unmarshal(payloadJSON, &claims); err != nil {
		return nil, fmt.Errorf("invalid payload")
	}

	exp, ok := claims["exp"].(float64)
	if !ok || time.Now().Unix() > int64(exp) {
		return nil, fmt.Errorf("token expired")
	}

	userID, ok := claims["user_id"].(float64)
	if !ok {
		return nil, fmt.Errorf("invalid user_id claim")
	}

	email, ok := claims["email"].(string)
	if !ok {
		return nil, fmt.Errorf("invalid email claim")
	}

	role, ok := claims["role"].(string)
	if !ok {
		return nil, fmt.Errorf("invalid role claim")
	}

	return &models.JWTClaims{
		UserID: int(userID),
		Email:  email,
		Role:   role,
	}, nil
}

// createSignature creates HMAC SHA256 signature
func (a *authService) createSignature(message string) string {
	h := hmac.New(sha256.New, []byte(a.jwtSecret))
	h.Write([]byte(message))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}
