package user

import (
	"context"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"

	"github.com/google/uuid"
)

type Service interface {
	GetProfile(ctx context.Context, userID uuid.UUID) (*domain.User, error)
	UpdateProfile(ctx context.Context, userID uuid.UUID, params UpdateParams) (*domain.User, error)
}

type service struct {
	repo Repository
}

func NewService(repo Repository) Service {
	return &service{repo: repo}
}

func (s *service) GetProfile(ctx context.Context, userID uuid.UUID) (*domain.User, error) {
	return s.repo.GetByID(ctx, userID)
}

func (s *service) UpdateProfile(ctx context.Context, userID uuid.UUID, params UpdateParams) (*domain.User, error) {
	return s.repo.Update(ctx, userID, params)
}
