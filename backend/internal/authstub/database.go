package authstub

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/event-intel/event-intel/backend/internal/demodata"
	"github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func OpenSQLite(path string) (*gorm.DB, error) {
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("create SQLite directory: %w", err)
		}
	}
	dsn := path
	if path == ":memory:" {
		dsn = "file:alpha-auth-stub?mode=memory&cache=shared"
	}
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("open auth stub database: %w", err)
	}
	if err := db.AutoMigrate(&User{}, &Company{}); err != nil {
		return nil, fmt.Errorf("migrate auth stub database: %w", err)
	}
	if err := SeedSQLite(db); err != nil {
		return nil, err
	}
	return db, nil
}

func SeedSQLite(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, fixture := range demodata.Users() {
			companies := make([]Company, 0, len(fixture.Companies))
			for _, fixtureCompany := range fixture.Companies {
				company := Company{ID: fixtureCompany.StubID, SyntheticU: fixtureCompany.SyntheticU, Name: fixtureCompany.Name}
				if err := tx.Clauses(clause.OnConflict{
					Columns:   []clause.Column{{Name: "id"}},
					DoUpdates: clause.AssignmentColumns([]string{"synthetic_u", "name"}),
				}).Create(&company).Error; err != nil {
					return fmt.Errorf("seed auth stub company %d: %w", company.ID, err)
				}
				companies = append(companies, company)
			}

			hash, err := bcrypt.GenerateFromPassword([]byte(fixture.Password), bcrypt.DefaultCost)
			if err != nil {
				return fmt.Errorf("hash demo password: %w", err)
			}
			user := User{
				ID:                fixture.StubID,
				MainServiceUserID: fixture.ID,
				Email:             fixture.Email,
				PasswordHash:      hash,
			}
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "id"}},
				DoUpdates: clause.AssignmentColumns([]string{"main_service_user_id", "email", "password_hash"}),
			}).Create(&user).Error; err != nil {
				return fmt.Errorf("seed auth stub user %d: %w", user.ID, err)
			}
			if err := tx.Model(&user).Association("Companies").Replace(companies); err != nil {
				return fmt.Errorf("assign demo companies to %s: %w", user.Email, err)
			}
		}
		return nil
	})
}
