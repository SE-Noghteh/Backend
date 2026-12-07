package entities

import "time"

type PassportSkill struct {
	Name                       string   `json:"name"`
	Source                     string   `json:"source" enums:"verified"`
	CollaborationCount         int      `json:"collaboration_count"`
	AverageRating              *float64 `json:"average_rating" extensions:"x-nullable"`
	LastCollaborationStartedOn string   `json:"last_collaboration_started_on,omitempty" format:"date"`
}

type PassportSkillEvidence struct {
	Skills   []string `gorm:"serializer:json"`
	Rating   *int
	StartsOn string
}

type PassportActivityMonth struct {
	Year            int     `json:"year"`
	Month           int     `json:"month"`
	WorkHours       float64 `json:"work_hours"`
	InternshipHours float64 `json:"internship_hours"`
}

type PassportActivity struct {
	Months          []PassportActivityMonth `json:"months"`
	WorkHours       float64                 `json:"work_hours"`
	InternshipHours float64                 `json:"internship_hours"`
}

type PassportProject struct {
	ContractID      uint64         `json:"contract_id"`
	Title           string         `json:"title"`
	OpportunityType JobPostingType `json:"opportunity_type"`
	Rating          *int           `json:"rating"`
}

type PassportProjectDetail struct {
	PassportProject
	Skills []string                `json:"skills"`
	Files  []PassportPortfolioFile `json:"files"`
	Links  []string                `json:"links"`
}

type PassportPortfolioRecord struct {
	ID          uint64
	JobSeekerID uint64
	ContractID  *uint64
	Title       string
	Description string
	Skills      []string
	File        *JobPostingAttachment
	CreatedAt   time.Time
}

type PassportPortfolioFile struct {
	Name        string `json:"name,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	Size        int64  `json:"size,omitempty"`
	URL         string `json:"url"`
}

type PassportPortfolioItem struct {
	ID          uint64                  `json:"id"`
	Source      string                  `json:"source" enums:"personal,project"`
	Title       string                  `json:"title"`
	Description string                  `json:"description"`
	Skills      []string                `json:"skills"`
	Project     *PassportProject        `json:"project,omitempty"`
	Files       []PassportPortfolioFile `json:"files"`
	Links       []string                `json:"links"`
	CreatedAt   time.Time               `json:"created_at"`
}

type PassportPortfolioList struct {
	Items         []PassportPortfolioItem `json:"items"`
	PersonalCount int64                   `json:"personal_count"`
	ProjectCount  int64                   `json:"project_count"`
}

type PassportProjectSource struct {
	PassportProject
	Skills      []string
	Attachments []JobPostingAttachment
	FileURLs    []string
	Links       []string
}
