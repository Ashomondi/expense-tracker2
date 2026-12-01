package repository

import (
	"errors"

	"backend/models"

	"gorm.io/gorm"
)

type ExchangeRateRepository interface {
	LoadLatest() (*models.ExchangeRateSnapshot, error)
	Save(snapshot *models.ExchangeRateSnapshot) error
}

type exchangeRateRepository struct {
	db *gorm.DB
}

func NewExchangeRateRepository(db *gorm.DB) ExchangeRateRepository {
	return &exchangeRateRepository{db: db}
}

func (r *exchangeRateRepository) LoadLatest() (*models.ExchangeRateSnapshot, error) {
	var snapshot models.ExchangeRateSnapshot
	err := r.db.Order("updated_at desc").First(&snapshot).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &snapshot, nil
}

func (r *exchangeRateRepository) Save(snapshot *models.ExchangeRateSnapshot) error {
	snapshot.ID = 1

	var existing models.ExchangeRateSnapshot
	err := r.db.First(&existing, snapshot.ID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return r.db.Create(snapshot).Error
	}
	if err != nil {
		return err
	}

	return r.db.Model(&models.ExchangeRateSnapshot{}).
		Where("id = ?", snapshot.ID).
		Updates(map[string]interface{}{
			"base":       snapshot.Base,
			"rates_json": snapshot.RatesJSON,
			"updated_at": snapshot.UpdatedAt,
		}).Error
}
