package middleware

import (
	"github.com/golang-jwt/jwt/v5"
)

// JWTClaims представляет claims в JWT токене
type JWTClaims struct {
	UserID        string `json:"user_id"`
	Username      string `json:"username,omitempty"`
	Email         string `json:"email,omitempty"`
	Phone         string `json:"phone,omitempty"`
	Role          string `json:"role"`
	StaffRole     string `json:"staff_role,omitempty"`
	LegalEntityID string `json:"legal_entity_id,omitempty"`
	IsSuperAdmin  bool   `json:"is_super_admin,omitempty"`
	jwt.RegisteredClaims
}
