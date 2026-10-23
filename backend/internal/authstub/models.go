package authstub

import "github.com/google/uuid"

type User struct {
	ID                uint      `gorm:"primaryKey" json:"id"`
	MainServiceUserID uuid.UUID `gorm:"type:uuid;uniqueIndex;not null" json:"-"`
	Email             string    `gorm:"uniqueIndex;not null" json:"email"`
	PasswordHash      []byte    `gorm:"not null" json:"-"`
	Companies         []Company `gorm:"many2many:auth_stub_user_companies;" json:"companies,omitempty"`
}

func (User) TableName() string { return "auth_stub_users" }

type Company struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	MainServiceID uuid.UUID `gorm:"type:uuid;uniqueIndex;not null" json:"-"`
	Name          string    `gorm:"not null" json:"name"`
}

func (Company) TableName() string { return "auth_stub_companies" }
