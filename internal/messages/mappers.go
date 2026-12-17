package messages

import (
	"encoding/json"

	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/mapper"
)

func dbMessageToDomain(row *db.Message) (*domain.Message, error) {
	attachments := []domain.Attachment{}
	if len(row.Attachments) > 0 {
		if err := json.Unmarshal(row.Attachments, &attachments); err != nil {
			return nil, err
		}
	}
	return &domain.Message{
		ID:           row.ID,
		PatientID:    row.PatientID,
		SenderUserID: row.SenderUserID,
		SenderRole:   row.SenderRole,
		Kind:         row.Kind,
		Body:         row.Body,
		Attachments:  attachments,
		IsRead:       row.IsRead,
		ReadAt:       mapper.PgTimestamptzToTimePtr(row.ReadAt),
		CreatedAt:    row.CreatedAt,
	}, nil
}

func dbMessagesToDomain(rows []*db.Message) ([]*domain.Message, error) {
	out := make([]*domain.Message, 0, len(rows))
	for _, row := range rows {
		m, err := dbMessageToDomain(row)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}
