package models

import "time"

// ExchangeRateSnapshot stores the most recent successfully fetched exchange
// rates so the application can keep working after a restart or API outage.
// A single row (ID 1) is maintained.
type ExchangeRateSnapshot struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Base      string    `gorm:"size:8;not null" json:"base"`
	RatesJSON string    `gorm:"type:text;not null" json:"-"`
	UpdatedAt time.Time `gorm:"not null" json:"updated_at"`
}
