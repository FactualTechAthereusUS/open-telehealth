package messages

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/storage"

	"github.com/google/uuid"
)

// ErrForbidden is returned when a caller tries to act on a thread they don't own
// (a physician not assigned to the patient, or a patient sending a note).
var ErrForbidden = errors.New("forbidden")

// ErrEmptyMessage is returned when a send has neither body nor attachments.
var ErrEmptyMessage = errors.New("message must have a body or an attachment")

const threadLimit = 100

// PatientDirectory / PhysicianDirectory are the narrow slices of the patients/
// physicians services this package needs (wired in the container).
type PatientDirectory interface {
	GetPatientByUserID(ctx context.Context, userID uuid.UUID) (*domain.Patient, error)
	GetPatientByID(ctx context.Context, id uuid.UUID) (*domain.Patient, error)
}

type PhysicianDirectory interface {
	GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.Physician, error)
}

// AttachmentInput is one already-uploaded file the client references by its
// presigned s3_key when sending a message.
type AttachmentInput struct {
	S3Key       string
	FileName    string
	ContentType string
	SizeBytes   int64
}

// Thread is a patient's messages plus the caller's unread count.
type Thread struct {
	Messages []*domain.Message
	Unread   int64
}

// Presigned is a presigned upload target returned to the browser.
type Presigned struct {
	UploadURL string
	S3Key     string
}

type Service interface {
	PresignUpload(ctx context.Context, fileName, contentType string, size int64) (*Presigned, error)

	// Patient side (thread key = the caller's own patient row).
	PatientThread(ctx context.Context, userID uuid.UUID) (*Thread, error)
	PatientSend(ctx context.Context, userID uuid.UUID, body string, atts []AttachmentInput) (*domain.Message, error)
	PatientMarkRead(ctx context.Context, userID uuid.UUID) error

	// Physician side (thread key = an assigned patient).
	Inbox(ctx context.Context, physicianUserID uuid.UUID) ([]InboxItem, error)
	PhysicianThread(ctx context.Context, physicianUserID, patientID uuid.UUID) (*Thread, error)
	PhysicianSend(ctx context.Context, physicianUserID, patientID uuid.UUID, kind domain.MessageKind, body string, atts []AttachmentInput) (*domain.Message, error)
	PhysicianMarkRead(ctx context.Context, physicianUserID, patientID uuid.UUID) error

	// Admin read-only oversight: any patient's thread, no membership check
	// (the route is already admin-gated).
	AdminThread(ctx context.Context, patientID uuid.UUID) (*Thread, error)
}

type service struct {
	repo       Repository
	patients   PatientDirectory
	physicians PhysicianDirectory
	store      storage.Store
}

func NewService(repo Repository, patients PatientDirectory, physicians PhysicianDirectory, store storage.Store) Service {
	return &service{repo: repo, patients: patients, physicians: physicians, store: store}
}

func (s *service) PresignUpload(ctx context.Context, fileName, contentType string, size int64) (*Presigned, error) {
	if _, err := s.store.ValidateUpload(contentType, size); err != nil {
		return nil, err
	}
	key := "messages/" + uuid.NewString() + "/" + sanitizeFileName(fileName)
	url, err := s.store.PresignPut(ctx, key, contentType)
	if err != nil {
		return nil, err
	}
	return &Presigned{UploadURL: url, S3Key: key}, nil
}

// ---- patient side ----

func (s *service) PatientThread(ctx context.Context, userID uuid.UUID) (*Thread, error) {
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.thread(ctx, patient.ID, userID)
}

func (s *service) PatientSend(ctx context.Context, userID uuid.UUID, body string, atts []AttachmentInput) (*domain.Message, error) {
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.send(ctx, patient.ID, userID, domain.MessageSenderPatient, domain.MessageKindText, body, atts)
}

func (s *service) PatientMarkRead(ctx context.Context, userID uuid.UUID) error {
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return err
	}
	return s.repo.MarkRead(ctx, patient.ID, userID)
}

// ---- physician side ----

func (s *service) Inbox(ctx context.Context, physicianUserID uuid.UUID) ([]InboxItem, error) {
	phys, err := s.physicians.GetByUserID(ctx, physicianUserID)
	if err != nil {
		return nil, err
	}
	return s.repo.ListInbox(ctx, phys.ID)
}

func (s *service) PhysicianThread(ctx context.Context, physicianUserID, patientID uuid.UUID) (*Thread, error) {
	if err := s.assertPhysicianOwns(ctx, physicianUserID, patientID); err != nil {
		return nil, err
	}
	return s.thread(ctx, patientID, physicianUserID)
}

func (s *service) PhysicianSend(ctx context.Context, physicianUserID, patientID uuid.UUID, kind domain.MessageKind, body string, atts []AttachmentInput) (*domain.Message, error) {
	if err := s.assertPhysicianOwns(ctx, physicianUserID, patientID); err != nil {
		return nil, err
	}
	if kind != domain.MessageKindText && kind != domain.MessageKindNote {
		kind = domain.MessageKindText
	}
	return s.send(ctx, patientID, physicianUserID, domain.MessageSenderPhysician, kind, body, atts)
}

func (s *service) PhysicianMarkRead(ctx context.Context, physicianUserID, patientID uuid.UUID) error {
	if err := s.assertPhysicianOwns(ctx, physicianUserID, patientID); err != nil {
		return err
	}
	return s.repo.MarkRead(ctx, patientID, physicianUserID)
}

// ---- admin ----

func (s *service) AdminThread(ctx context.Context, patientID uuid.UUID) (*Thread, error) {
	msgs, err := s.repo.ListThread(ctx, patientID, threadLimit)
	if err != nil {
		return nil, err
	}
	s.presignReadURLs(ctx, msgs)
	return &Thread{Messages: msgs, Unread: 0}, nil
}

// ---- shared ----

func (s *service) assertPhysicianOwns(ctx context.Context, physicianUserID, patientID uuid.UUID) error {
	phys, err := s.physicians.GetByUserID(ctx, physicianUserID)
	if err != nil {
		return err
	}
	owns, err := s.repo.PhysicianOwnsPatient(ctx, phys.ID, patientID)
	if err != nil {
		return err
	}
	if !owns {
		return ErrForbidden
	}
	return nil
}

func (s *service) thread(ctx context.Context, patientID, recipientUserID uuid.UUID) (*Thread, error) {
	msgs, err := s.repo.ListThread(ctx, patientID, threadLimit)
	if err != nil {
		return nil, err
	}
	s.presignReadURLs(ctx, msgs)
	unread, err := s.repo.CountUnread(ctx, patientID, recipientUserID)
	if err != nil {
		return nil, err
	}
	return &Thread{Messages: msgs, Unread: unread}, nil
}

func (s *service) send(ctx context.Context, patientID, senderUserID uuid.UUID, role domain.MessageSenderRole, kind domain.MessageKind, body string, atts []AttachmentInput) (*domain.Message, error) {
	body = strings.TrimSpace(body)
	built, err := s.buildAttachments(atts)
	if err != nil {
		return nil, err
	}
	if body == "" && len(built) == 0 {
		return nil, ErrEmptyMessage
	}
	raw, err := json.Marshal(built)
	if err != nil {
		return nil, err
	}
	var bodyPtr *string
	if body != "" {
		bodyPtr = &body
	}
	msg, err := s.repo.Create(ctx, CreateParams{
		PatientID:    patientID,
		SenderUserID: senderUserID,
		SenderRole:   role,
		Kind:         kind,
		Body:         bodyPtr,
		Attachments:  raw,
	})
	if err != nil {
		return nil, err
	}
	s.presignReadURLs(ctx, []*domain.Message{msg})
	return msg, nil
}

func (s *service) buildAttachments(atts []AttachmentInput) ([]domain.Attachment, error) {
	out := make([]domain.Attachment, 0, len(atts))
	for _, a := range atts {
		kind, err := s.store.ValidateUpload(a.ContentType, a.SizeBytes)
		if err != nil {
			return nil, err
		}
		out = append(out, domain.Attachment{
			S3Key:       a.S3Key,
			FileName:    a.FileName,
			ContentType: a.ContentType,
			SizeBytes:   a.SizeBytes,
			Kind:        kind,
		})
	}
	return out, nil
}

// presignReadURLs fills each attachment's short-lived GET url (best-effort).
func (s *service) presignReadURLs(ctx context.Context, msgs []*domain.Message) {
	for _, m := range msgs {
		for i := range m.Attachments {
			if url, err := s.store.PresignGet(ctx, m.Attachments[i].S3Key); err == nil {
				m.Attachments[i].URL = url
			}
		}
	}
}

func sanitizeFileName(name string) string {
	name = strings.ReplaceAll(name, "/", "_")
	name = strings.ReplaceAll(name, "\\", "_")
	name = strings.TrimSpace(name)
	if name == "" {
		return "file"
	}
	return name
}
