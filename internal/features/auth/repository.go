package auth

import (
	"context"
	"errors"
	"log"
	"os"
	"zelko/internal/models"
	"zelko/internal/shared/errorsx"
	"zelko/internal/shared/helper"

	"gorm.io/gorm"
)

type PostgresRepository struct {
	db *gorm.DB
}

func NewPostgresRepository(db *gorm.DB) Repository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) WithTransaction(ctx context.Context, fn func(repo *PostgresRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRepo := &PostgresRepository{db: tx}
		return fn(txRepo)
	})
}

func (r *PostgresRepository) Register(ctx context.Context, user *models.Auth) error {
	return helper.TranslateDBError(r.db.WithContext(ctx).Create(user).Error)
}

func (r *PostgresRepository) GetByEmail(ctx context.Context, email string) (*models.Auth, error) {
	var user models.Auth
	err := r.db.WithContext(ctx).Where("email = ? AND email_confirmed = ? AND active = ?", email, true, true).First(&user).Error

	if err != nil {
		if errors.Is(helper.TranslateDBError(err), errorsx.ErrNotFound) {
			return nil, nil
		}
		return nil, helper.TranslateDBError(err)
	}

	return &user, nil
}

func (r *PostgresRepository) GetByEmailAny(ctx context.Context, email string) (*models.Auth, error) {
	var user models.Auth
	err := r.db.WithContext(ctx).Where("email = ?", email).First(&user).Error

	if err != nil {
		if errors.Is(helper.TranslateDBError(err), errorsx.ErrNotFound) {
			return nil, nil
		}
		return nil, helper.TranslateDBError(err)
	}

	return &user, nil
}

func (r *PostgresRepository) GetBasicByID(ctx context.Context, id uint64) (*UserBasic, error) {
	var user UserBasic
	err := r.db.WithContext(ctx).Model(&models.Auth{}).Where("id = ? AND email_confirmed = ? AND active = ?", id, true, true).Take(&user).Error
	if err != nil {
		if errors.Is(helper.TranslateDBError(err), errorsx.ErrNotFound) {
			return nil, nil
		}
		return nil, helper.TranslateDBError(err)
	}

	return &user, nil
}

func (r *PostgresRepository) GetBasicByEmail(ctx context.Context, email string) (*UserBasic, error) {
	var user UserBasic
	err := r.db.WithContext(ctx).Model(&models.Auth{}).Where("email = ? AND email_confirmed = ? AND active = ?", email, true, true).Take(&user).Error
	if err != nil {
		if errors.Is(helper.TranslateDBError(err), errorsx.ErrNotFound) {
			return nil, nil
		}
		return nil, helper.TranslateDBError(err)
	}

	return &user, nil
}

func (r *PostgresRepository) ExistsByEmail(ctx context.Context, email string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&models.Auth{}).Where("email = ?", email).Count(&count).Error
	if err != nil {
		return false, helper.TranslateDBError(err)
	}

	return count > 0, nil
}

func (r *PostgresRepository) CountUsers(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&models.Auth{}).Count(&count).Error
	if err != nil {
		return 0, helper.TranslateDBError(err)
	}
	return count, nil
}

func (r *PostgresRepository) GetActiveUserByEmail(ctx context.Context, email string) (*models.Auth, error) {
	var user models.Auth
	err := r.db.WithContext(ctx).
		Where("email = ?", email).First(&user).Error

	if err != nil {
		if errors.Is(helper.TranslateDBError(err), errorsx.ErrNotFound) {
			return nil, nil
		}
		return nil, helper.TranslateDBError(err)
	}

	if !user.Active {
		log.Printf("Intento de inicio de sesión con cuenta inactiva: %s", email)
		return nil, errorsx.ErrCodeAccountInactive
	}

	if !user.EmailConfirmed {
		log.Printf("Intento de inicio de sesión con email no verificado: %s", email)
		return nil, errorsx.ErrCodeEmailNotVerified
	}

	return &user, nil
}

func (r *PostgresRepository) GetByID(ctx context.Context, userId uint64) (*models.Auth, error) {
	var user models.Auth
	err := r.db.WithContext(ctx).Where("id = ? AND active = ? AND email_confirmed = ?", userId, true, true).First(&user).Error
	if err != nil {
		if errors.Is(helper.TranslateDBError(err), errorsx.ErrNotFound) {
			return nil, nil
		}
		return nil, helper.TranslateDBError(err)
	}

	return &user, nil
}

func (r *PostgresRepository) UpdateEmailConfirm(ctx context.Context, userId uint64) error {
	return helper.TranslateDBError(r.db.WithContext(ctx).Model(&models.Auth{}).Where("id = ?", userId).Update("email_confirmed", true).Error)
}

func (r *PostgresRepository) UpdatePassword(ctx context.Context, userId uint64, newPassword string) error {
	return helper.TranslateDBError(r.db.WithContext(ctx).Model(&models.Auth{}).Where("id = ?", userId).Update("password_hash", newPassword).Error)
}

func (r *PostgresRepository) SetTwoFactor(ctx context.Context, userId uint64, enabled bool, secret string) error {
	updates := map[string]any{
		"two_factor_enabled": enabled,
		"two_factor_secret":  "",
	}

	if enabled {
		updates["two_factor_secret"] = secret
	}

	return helper.TranslateDBError(r.db.WithContext(ctx).Model(&models.Auth{}).
		Where("id = ?", userId).
		Updates(updates).Error)
}

func (r *PostgresRepository) ChangeStatus(ctx context.Context, id uint64, active bool) error {
	return helper.TranslateDBError(r.db.WithContext(ctx).Model(&models.Auth{}).Where("id = ?", id).Update("active", active).Error)
}

func (r *PostgresRepository) DeleteByID(ctx context.Context, id uint64) error {
	return helper.TranslateDBError(r.db.WithContext(ctx).Where("id = ?", id).Delete(&models.Auth{}).Error)
}

func (r *PostgresRepository) DeleteDefaultUser(ctx context.Context) error {
	defaultEmail := os.Getenv("DEFAULT_USER_EMAIL")
	if defaultEmail == "" {
		return nil
	}

	var auth models.Auth
	if err := r.db.WithContext(ctx).Where("email = ?", defaultEmail).First(&auth).Error; err != nil {
		return helper.TranslateDBError(err)
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.WithContext(ctx).Where("auth_id = ?", auth.ID).Delete(&models.User{}).Error; err != nil {
			return helper.TranslateDBError(err)
		}
		if err := tx.WithContext(ctx).Where("id = ?", auth.ID).Delete(&models.Auth{}).Error; err != nil {
			return helper.TranslateDBError(err)
		}
		return nil
	})
}

func (r *PostgresRepository) UpdateEmail(ctx context.Context, id uint64, email string) error {
	result := r.db.WithContext(ctx).Model(&models.Auth{}).Where("id = ?", id).Updates(map[string]any{
		"email":           email,
		"email_confirmed": false,
	})

	if result.Error != nil {
		return helper.TranslateDBError(result.Error)
	}

	if result.RowsAffected == 0 {
		return errorsx.ErrNotFound
	}

	return nil
}
