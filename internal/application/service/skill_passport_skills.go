package service

import (
	"context"
	"math"
	"slices"
	"strings"

	"zedlancer/backend/internal/domain/entities"
)

func (s *SkillPassportService) Skills(ctx context.Context, seekerID uint64) ([]entities.PassportSkill, error) {
	collaborations, err := s.repo.SkillEvidence(ctx, seekerID)
	if err != nil {
		return nil, err
	}

	type skillTotals struct {
		entities.PassportSkill
		scoreSum   int
		ratedCount int
	}
	totals := make(map[string]*skillTotals)
	for _, collaboration := range collaborations {
		seen := make(map[string]bool, len(collaboration.Skills))
		for _, name := range collaboration.Skills {
			key := entities.NormalizeOpportunityText(name)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			skill := totals[key]
			if skill == nil {
				skill = &skillTotals{PassportSkill: entities.PassportSkill{
					Name: strings.TrimSpace(name), Source: "verified",
					LastCollaborationStartedOn: collaboration.StartsOn,
				}}
				totals[key] = skill
			}
			skill.CollaborationCount++
			if collaboration.Rating != nil {
				skill.scoreSum += *collaboration.Rating
				skill.ratedCount++
			}
		}
	}
	skills := make([]entities.PassportSkill, 0, len(totals))
	for _, skill := range totals {
		if skill.ratedCount > 0 {
			average := math.Round(float64(skill.scoreSum)*100/float64(skill.ratedCount)) / 100
			skill.AverageRating = &average
		}
		skills = append(skills, skill.PassportSkill)
	}
	slices.SortFunc(skills, func(a, b entities.PassportSkill) int {
		if a.CollaborationCount != b.CollaborationCount {
			return b.CollaborationCount - a.CollaborationCount
		}
		return strings.Compare(entities.NormalizeOpportunityText(a.Name), entities.NormalizeOpportunityText(b.Name))
	})
	return skills, nil
}
