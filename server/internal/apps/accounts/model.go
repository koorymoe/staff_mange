package accounts

import "time"

// Account ما يطلع بيه hash كلمة السر أبداً.
type Account struct {
	ID                 string     `json:"id"`
	Kind               string     `json:"kind"`
	Username           string     `json:"username"`
	DisplayName        string     `json:"displayName"`
	Phone              *string    `json:"phone"`
	Email              *string    `json:"email"`
	IsOwner            bool       `json:"isOwner"`
	Active             bool       `json:"active"`
	DeactivatedAt      *time.Time `json:"deactivatedAt"`
	DeactivationReason *string    `json:"deactivationReason"`
	LastLoginAt        *time.Time `json:"lastLoginAt"`
	CreatedAt          time.Time  `json:"createdAt"`
}

const accountCols = `id, kind, username, display_name, phone, email, is_owner, active,
	deactivated_at, deactivation_reason, last_login_at, created_at`

type scanner interface{ Scan(dest ...any) error }

func scanAccount(s scanner) (Account, error) {
	var a Account
	err := s.Scan(&a.ID, &a.Kind, &a.Username, &a.DisplayName, &a.Phone, &a.Email, &a.IsOwner, &a.Active,
		&a.DeactivatedAt, &a.DeactivationReason, &a.LastLoginAt, &a.CreatedAt)
	return a, err
}
