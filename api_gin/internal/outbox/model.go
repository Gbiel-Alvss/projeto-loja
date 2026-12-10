package outbox

import (
	"encoding/json"
	"time"

	"gorm.io/gorm"
)

type OutboxEvent struct {
	ID          int64      `json:"id" gorm:"primaryKey"`
	TenantID    string     `json:"-" gorm:"size:64;not null;default:default;index"`
	EventType   string     `json:"event_type" gorm:"size:100;not null"`
	AggregateID int64      `json:"aggregate_id" gorm:"not null"`
	Payload     string     `json:"payload" gorm:"type:text;not null"`
	Status      string     `json:"status" gorm:"size:32;default:PENDING;index"`
	Attempts    int        `json:"attempts" gorm:"default:0"`
	LastError   string     `json:"last_error,omitempty" gorm:"type:text"`
	CreatedAt   time.Time  `json:"created_at"`
	ProcessedAt *time.Time `json:"processed_at,omitempty"`
}

func (OutboxEvent) TableName() string {
	return "outbox_events"
}

// RegistrarEventoTx grava um evento na tabela outbox dentro de uma transação GORM existente.
func RegistrarEventoTx(tx *gorm.DB, tenantID, eventType string, aggregateID int64, dados any) error {
	payloadBytes, err := json.Marshal(dados)
	if err != nil {
		return err
	}
	evento := OutboxEvent{
		TenantID:    tenantID,
		EventType:   eventType,
		AggregateID: aggregateID,
		Payload:     string(payloadBytes),
		Status:      "PENDING",
	}
	return tx.Create(&evento).Error
}
