package models

import "github.com/engigu/baihu-panel/internal/constant"

// These records are additive. Tokens and raw payloads are deliberately excluded from JSON.
type WebhookTrigger struct {
	ID                string `json:"id" gorm:"primaryKey;size:40"`
	TaskID            string `json:"task_id" gorm:"size:20;uniqueIndex"`
	EndpointID        string `json:"endpoint_id" gorm:"size:40;uniqueIndex"`
	TokenHash         string `json:"-" gorm:"size:64"`
	CredentialVersion int64  `json:"credential_version"`
	Enabled           bool   `json:"enabled"`
	MaxBodyBytes      int64  `json:"max_body_bytes"`
	IdempotencyMode   string `json:"idempotency_mode"`
	HeadersJSON       string `json:"-" gorm:"type:text"`
	QueryJSON         string `json:"-" gorm:"type:text"`
	CreatedAt         int64  `json:"created_at" gorm:"autoCreateTime:milli"`
	UpdatedAt         int64  `json:"updated_at" gorm:"autoUpdateTime:milli"`
}

func (WebhookTrigger) TableName() string { return constant.TablePrefix + "webhook_triggers" }

type WebhookDelivery struct {
	ID                 string  `json:"id" gorm:"primaryKey;size:40"`
	TriggerID          string  `json:"trigger_id" gorm:"size:40;uniqueIndex:,composite:wh_delivery_idem;index"`
	TaskID             string  `json:"task_id" gorm:"size:20;index"`
	CredentialVersion  int64   `json:"credential_version"`
	ReplayOf           string  `json:"replay_of,omitempty" gorm:"size:40"`
	ReplayActor        string  `json:"replay_actor,omitempty"`
	IdempotencyHash    *string `json:"-" gorm:"size:64;uniqueIndex:,composite:wh_delivery_idem"`
	RequestFingerprint string  `json:"-" gorm:"size:64"`
	Method             string  `json:"method"`
	ContentType        string  `json:"content_type"`
	BodyRaw            string  `json:"-" gorm:"type:text"`
	BodyBytes          int64   `json:"body_bytes"`
	BodySHA256         string  `json:"body_sha256"`
	HeadersJSON        string  `json:"-" gorm:"type:text"`
	QueryJSON          string  `json:"-" gorm:"type:text"`
	Status             string  `json:"status" gorm:"size:24;index"`
	DispatchToken      string  `json:"-" gorm:"size:40"`
	NextAttemptAt      int64   `json:"-" gorm:"index"`
	LatestLogID        string  `json:"log_id,omitempty" gorm:"size:40"`
	CommandSHA256      string  `json:"command_sha256,omitempty"`
	ErrorCode          string  `json:"error_code,omitempty"`
	ErrorSummary       string  `json:"error_summary,omitempty"`
	ReceivedAt         int64   `json:"received_at" gorm:"index"`
	StartedAt          int64   `json:"started_at,omitempty"`
	FinishedAt         int64   `json:"finished_at,omitempty" gorm:"index"`
	PayloadAvailable   bool    `json:"payload_available"`
}

func (WebhookDelivery) TableName() string { return constant.TablePrefix + "webhook_deliveries" }

type WebhookAttempt struct {
	ID         string `json:"id" gorm:"primaryKey;size:40"`
	DeliveryID string `json:"delivery_id" gorm:"size:40;uniqueIndex:,composite:wh_attempt"`
	AttemptNo  int    `json:"attempt_no" gorm:"uniqueIndex:,composite:wh_attempt"`
	LogID      string `json:"log_id,omitempty"`
	Status     string `json:"status"`
	ErrorCode  string `json:"error_code,omitempty"`
	StartedAt  int64  `json:"started_at"`
	FinishedAt int64  `json:"finished_at,omitempty"`
}

func (WebhookAttempt) TableName() string { return constant.TablePrefix + "webhook_attempts" }

// A restore is an operator decision, not permission to replay uncertain work.
type WebhookControl struct {
	ID     string `gorm:"primaryKey;size:20"`
	Paused bool
}

func (WebhookControl) TableName() string { return constant.TablePrefix + "webhook_control" }
