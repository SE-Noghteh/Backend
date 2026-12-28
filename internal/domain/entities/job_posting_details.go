package entities

type JobPostingType string

const (
	WorkPosting       JobPostingType = "work"
	InternshipPosting JobPostingType = "internship"
)

type PostingSkillLevel string

const (
	PostingSkillBeginner     PostingSkillLevel = "beginner"
	PostingSkillIntermediate PostingSkillLevel = "intermediate"
	PostingSkillAdvanced     PostingSkillLevel = "advanced"
)

func (level PostingSkillLevel) Valid() bool {
	return level == PostingSkillBeginner || level == PostingSkillIntermediate || level == PostingSkillAdvanced
}

// JobPostingDetails contains the work and internship wizard terms. Monetary
// values are whole toman. Dates use Gregorian YYYY-MM-DD for API interchange.
type JobPostingDetails struct {
	AgreedHours            *int               `json:"agreed_hours,omitempty" minimum:"1" maximum:"100000"`
	OpportunityType        JobPostingType     `json:"opportunity_type" enums:"work,internship"`
	Category               string             `json:"category"`
	Skills                 []string           `json:"skills"`
	SkillLevel             PostingSkillLevel  `json:"skill_level,omitempty"`
	ApplyDeadline          string             `json:"apply_deadline" example:"2027-01-01"`
	WorkMode               string             `json:"work_mode,omitempty" enums:"online,onsite,hybrid"`
	MinimumAge             int                `json:"minimum_age" example:"14"`
	MaximumAge             int                `json:"maximum_age" example:"18"`
	AcceptUnder18          bool               `json:"accept_under_18"`
	RequiresParentApproval bool               `json:"requires_parent_approval"`
	StartDate              string             `json:"start_date,omitempty" format:"date"`
	DeliveryDeadline       string             `json:"delivery_deadline,omitempty"`
	DurationDays           int                `json:"duration_days,omitempty"`
	Deliverables           []string           `json:"deliverables,omitempty"`
	DeliveryFormats        []string           `json:"delivery_formats,omitempty"`
	ReleaseMode            WorkReleaseMode    `json:"release_mode,omitempty" enums:"per_version,end"`
	BudgetToman            int64              `json:"budget_toman,omitempty"`
	ExpectedOutput         string             `json:"expected_output,omitempty"`
	DeliveryFormat         string             `json:"delivery_format,omitempty"`
	Versions               []WorkVersionInput `json:"versions,omitempty"`
	Internship             *InternshipTerms   `json:"internship,omitempty"`
}

type InternshipTerms struct {
	AgeRange         string `json:"age_range,omitempty" enums:"15_to_18,18_plus,all_eligible" example:"18_plus"`
	LearningOutcomes string `json:"learning_outcomes" example:"برنامه‌ریزی تقویم محتوا و نوشتن کپشن"`
	Responsibilities string `json:"responsibilities,omitempty" example:"همکاری در تولید محتوا زیر نظر مربی"`
	Prerequisites    string `json:"prerequisites,omitempty" example:"آشنایی مقدماتی با کانوا"`
	DeliveryFormat   string `json:"delivery_format,omitempty" example:"گزارش متنی و لینک نمونه‌کار"`
	StartDate        string `json:"start_date" format:"date" example:"2027-02-01"`
	// Gregorian date calculated by adding duration_months in the Jalali calendar.
	EndDate           string `json:"end_date,omitempty" format:"date" readonly:"true"`
	DurationMonths    int    `json:"duration_months" minimum:"1" maximum:"24" example:"2"`
	HoursPerWeek      int    `json:"hours_per_week" minimum:"1" maximum:"168" example:"12"`
	Capacity          int    `json:"capacity,omitempty" minimum:"1" example:"3"`
	IssuesCertificate bool   `json:"issues_certificate" example:"true"`
	HasMonthlyStipend bool   `json:"has_monthly_stipend" swaggerignore:"true"`
	// Total stipend per intern, in whole toman. Omit or send zero for an unpaid internship.
	TotalStipendToman   int64                 `json:"total_stipend_toman,omitempty" minimum:"0" example:"12000000"`
	PaymentMode         InternshipPaymentMode `json:"payment_mode,omitempty" enums:"unpaid,end,per_stage" example:"end"`
	MonthlyStipendToman int64                 `json:"monthly_stipend_toman,omitempty" swaggerignore:"true"`
	DeliveryMode        string                `json:"delivery_mode,omitempty" enums:"final_only,staged" example:"staged"`
	// In order. Use at least two for staged delivery. A final_only plan may omit stages.
	Stages []InternshipStage      `json:"stages,omitempty"`
	Onsite *InternshipOnsiteTerms `json:"onsite,omitempty"`
}

type InternshipStage struct {
	// Stable identifier supplied by the client when creating a stage.
	ID                 string `json:"id" example:"first-draft"`
	Title              string `json:"title" example:"تقویم محتوا"`
	ExpectedOutput     string `json:"expected_output,omitempty" example:"طرح اولیه تقویم محتوا"`
	AcceptanceCriteria string `json:"acceptance_criteria,omitempty" example:"پوشش دو هفته"`
	Deadline           string `json:"deadline" format:"date" example:"2027-02-15"`
	RequiresFile       bool   `json:"requires_file" example:"false"`
	PaymentPercent     int    `json:"payment_percent,omitempty" minimum:"0" maximum:"100" example:"57"`
}

type InternshipOnsiteTerms struct {
	SupervisorName      string   `json:"supervisor_name"`
	SupervisorWorkPhone string   `json:"supervisor_work_phone"`
	Address             string   `json:"address"`
	AttendanceDays      []string `json:"attendance_days" example:"saturday,monday"`
	AttendanceHours     string   `json:"attendance_hours" example:"09:00–13:00"`
	TrainingPlan        string   `json:"training_plan"`
}

func (i InternshipTerms) SeatLimit() int {
	return max(i.Capacity, 1)
}

func (i InternshipTerms) UsesDeliveryPlan() bool {
	return i.DeliveryMode != ""
}

func (d JobPostingDetails) AllowsApplicantAge(age int) bool {
	return age >= d.MinimumAge && (d.MaximumAge == 0 || age <= d.MaximumAge) &&
		(age >= 18 || (d.AcceptUnder18 && d.RequiresParentApproval))
}
