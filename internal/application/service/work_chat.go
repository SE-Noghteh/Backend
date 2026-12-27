package service

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
)

var workChatClientID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func (s *WorkAgreementService) WorkChatActor(ctx context.Context, token string, role enums.AccountRole) (entities.AgreementActor, error) {
	switch role {
	case enums.RoleIndividualEmployer, enums.RoleLegalEmployer, enums.RoleJobSeeker:
		return s.actor(ctx, token, role)
	default:
		return entities.AgreementActor{}, domainerrors.ErrUnauthenticated
	}
}

func (s *WorkAgreementService) WorkChatMessages(ctx context.Context, actor entities.AgreementActor, id uint64, query entities.WorkChatQuery) (*entities.WorkChatPage, error) {
	if query.Limit < 1 || query.Limit > 100 {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	return s.repository().WorkChatMessages(ctx, actor, id, query)
}

func (s *WorkAgreementService) SendWorkChatMessage(ctx context.Context, actor entities.AgreementActor, id uint64, clientID, text string) (*entities.WorkChatMessage, error) {
	text = strings.TrimSpace(text)
	if !workChatClientID.MatchString(clientID) || text == "" || utf8.RuneCountInString(text) > 2000 || strings.ContainsRune(text, 0) {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	return s.repository().SaveWorkChatMessage(ctx, actor, id, clientID, text)
}
