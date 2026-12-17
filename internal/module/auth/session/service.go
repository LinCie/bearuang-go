package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"time"

	"bearuang/internal/platform/clock"
	"bearuang/internal/domain"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=service.go -destination=mock/repository.go -package=mock -mock_names=repository=MockRepository

type repository interface {
	Create(ctx context.Context, session domain.Session) (domain.Session, error)
	FindByHash(ctx context.Context, hash [32]byte) (domain.Session, error)
	UpdateIdle(ctx context.Context, id string, idleExpiresAt time.Time) (domain.Session, error)
	Revoke(ctx context.Context, id string) error
}

type service struct {
	repository repository
	clock      clock.Clock
}

func NewService(repository repository, clock clock.Clock) *service {
	return &service{
		repository: repository,
		clock:      clock,
	}
}

func (s *service) Create(ctx context.Context, userID string) (domain.Session, string, error) {
	token, err := s.generateSessionToken()
	if err != nil {
		return domain.Session{}, "", err
	}

	hash := s.hashSessionToken(token)
	now := s.clock.Now()

	session := domain.Session{
		UserID:            userID,
		TokenHash:         hash[:],
		CreatedAt:         now,
		IdleExpiresAt:     now.Add(IdleTTL),
		AbsoluteExpiresAt: now.Add(AbsoluteTTL),
	}

	session, err = s.repository.Create(ctx, session)
	if err != nil {
		return domain.Session{}, "", err
	}

	return session, token, nil
}

func (s *service) FindByToken(ctx context.Context, token string) (domain.Session, error) {
	hash := s.hashSessionToken(token)

	return s.repository.FindByHash(ctx, hash)
}

func (s *service) UpdateIdle(ctx context.Context, id string) (domain.Session, error) {
	idleExpiresAt := s.clock.Now().UTC().Add(IdleTTL)

	return s.repository.UpdateIdle(ctx, id, idleExpiresAt)
}

func (s *service) Revoke(ctx context.Context, id string) error {
	return s.repository.Revoke(ctx, id)
}

func (s *service) generateSessionToken() (string, error) {
	b := make([]byte, 32)

	if _, err := rand.Read(b); err != nil {
		return "", domain.ErrSessionTokenFailsToGenerate
	}

	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *service) hashSessionToken(token string) [32]byte {
	return sha256.Sum256([]byte(token))
}
