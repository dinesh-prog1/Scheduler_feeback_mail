package models

type AdminUser struct {
	ID           int    `gorm:"primaryKey;column:id" db:"id"`
	Email        string `gorm:"column:email" db:"email"`
	PasswordHash string `gorm:"column:password_hash" db:"password_hash"`
	Role         string `gorm:"column:role" db:"role"` // admin, manager, viewer, etc.
}

func (AdminUser) TableName() string {
	return "admins"
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginResponse struct {
	Token string `json:"token"`
}

type JWTClaims struct {
	UserID int    `json:"user_id"`
	Email  string `json:"email"`
	Role   string `json:"role"`
}
