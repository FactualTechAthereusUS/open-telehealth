package messages

import (
	"context"
	"time"

	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/mapper"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CreateParams is a new message to insert. Attachments is the already-marshaled
// JSONB array (without presigned URLs — those are added on read only).
type CreateParams struct {
	PatientID    uuid.UUID
	SenderUserID uuid.UUID
	SenderRole   domain.MessageSenderRole
	Kind         domain.MessageKind
	Body         *string
	Attachments  []byte
}

// InboxItem is one row of a physician's inbox: an assigned patient + their latest
// message preview + unread-from-patient count.
type InboxItem struct {
	PatientID uuid.UUID
	FirstName string
	LastName  string
	LastBody  string
	LastKind  string
	LastAt    *time.Time
	Unread    int64
}

type Repository interface {
	Create(ctx context.Context, p CreateParams) (*domain.Message, error)
	ListThread(ctx context.Context, patientID uuid.UUID, limit int32) ([]*domain.Message, error)
	CountUnread(ctx context.Context, patientID, recipientUserID uuid.UUID) (int64, error)
	MarkRead(ctx context.Context, patientID, recipientUserID uuid.UUID) error
	ListNotes(ctx context.Context, patientID uuid.UUID) ([]*domain.Message, error)
	PhysicianOwnsPatient(ctx context.Context, physicianID, patientID uuid.UUID) (bool, error)
	ListInbox(ctx context.Context, physicianID uuid.UUID) ([]InboxItem, error)
}

type repository struct {
	q *db.Queries
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{q: db.New(pool)}
}

func (r *repository) Create(ctx context.Context, p CreateParams) (*domain.Message, error) {
	row, err := r.q.CreateMessage(ctx, db.CreateMessageParams{
		PatientID:    p.PatientID,
		SenderUserID: p.SenderUserID,
		SenderRole:   string(p.SenderRole),
		Kind:         string(p.Kind),
		Body:         p.Body,
		Attachments:  p.Attachments,
	})
	if err != nil {
		return nil, err
	}
	return dbMessageToDomain(row)
}

func (r *repository) ListThread(ctx context.Context, patientID uuid.UUID, limit int32) ([]*domain.Message, error) {
	rows, err := r.q.ListThreadByPatient(ctx, db.ListThreadByPatientParams{PatientID: patientID, Limit: limit})
	if err != nil {
		return nil, err
	}
	return dbMessagesToDomain(rows)
}

func (r *repository) CountUnread(ctx context.Context, patientID, recipientUserID uuid.UUID) (int64, error) {
	return r.q.CountUnreadForRecipient(ctx, db.CountUnreadForRecipientParams{
		PatientID:    patientID,
		SenderUserID: recipientUserID,
	})
}

func (r *repository) MarkRead(ctx context.Context, patientID, recipientUserID uuid.UUID) error {
	return r.q.MarkThreadRead(ctx, db.MarkThreadReadParams{
		PatientID:    patientID,
		SenderUserID: recipientUserID,
	})
}

func (r *repository) ListNotes(ctx context.Context, patientID uuid.UUID) ([]*domain.Message, error) {
	rows, err := r.q.ListNotesByPatient(ctx, patientID)
	if err != nil {
		return nil, err
	}
	return dbMessagesToDomain(rows)
}

func (r *repository) PhysicianOwnsPatient(ctx context.Context, physicianID, patientID uuid.UUID) (bool, error) {
	return r.q.PhysicianOwnsPatient(ctx, db.PhysicianOwnsPatientParams{
		AssignedPhysicianID: mapper.UUIDToPgUUID(physicianID),
		PatientID:           mapper.UUIDToPgUUID(patientID),
	})
}

func (r *repository) ListInbox(ctx context.Context, physicianID uuid.UUID) ([]InboxItem, error) {
	rows, err := r.q.ListInboxForPhysician(ctx, mapper.UUIDToPgUUID(physicianID))
	if err != nil {
		return nil, err
	}
	items := make([]InboxItem, 0, len(rows))
	for _, row := range rows {
		it := InboxItem{
			PatientID: row.PatientID,
			FirstName: row.FirstName,
			LastName:  row.LastName,
			LastBody:  row.LastBody,
			LastKind:  row.LastKind,
			Unread:    row.Unread,
		}
		if t, ok := row.LastAt.(time.Time); ok {
			it.LastAt = &t
		}
		items = append(items, it)
	}
	return items, nil
}
