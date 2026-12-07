package entities

type EmployerApplicantApplication struct {
	EmployerJobApplication
	Age                     int              `json:"age"`
	Verified                bool             `json:"verified"`
	CompletedCollaborations int64            `json:"completed_collaborations"`
	MatchedSkills           []string         `json:"matched_skills"`
	RelatedPortfolio        PortfolioPreview `json:"related_portfolio"`
}

type PortfolioPreview struct {
	Items []PassportPortfolioItem `json:"items"`
	Total int64                   `json:"total"`
}

type EmployerApplicantResume struct {
	AboutMe                 string                  `json:"about_me"`
	CompletedCollaborations int64                   `json:"completed_collaborations"`
	AverageRating           *float64                `json:"average_rating" extensions:"x-nullable"`
	OnTimeDeliveryPercent   *int                    `json:"on_time_delivery_percent" extensions:"x-nullable"`
	Skills                  []PassportSkill         `json:"skills"`
	ProfileSkills           []string                `json:"profile_skills"`
	RecentCollaborations    []PassportCollaboration `json:"recent_collaborations"`
}

type OwnedApplicant struct {
	EmployerJobApplication
	PostingSkills []string `gorm:"serializer:json"`
	MatchedSkills []string `gorm:"serializer:json"`
}
