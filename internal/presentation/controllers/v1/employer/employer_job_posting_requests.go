package employer

import (
	"encoding/json"
	"errors"
	"io"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/exceptions"
	"zedlancer/backend/internal/presentation/controllers"
)

type postingTermsRequest struct {
	AgreedHours *int   `json:"agreed_hours,omitempty" minimum:"1" maximum:"100000"`
	Category    string `json:"category" binding:"required" minLength:"1" maxLength:"200" example:"طراحی و گرافیک"`
	// Optional distinct skill names. At most 30 names, each at most 100 characters.
	Skills     []string                   `json:"skills" binding:"max=30,unique" example:"طراحی گرافیک,تایپوگرافی"`
	SkillLevel entities.PostingSkillLevel `json:"skill_level,omitempty" swaggertype:"string" enums:"beginner,intermediate,advanced" example:"beginner"`
	// Gregorian application deadline in YYYY-MM-DD format.
	ApplyDeadline string `json:"apply_deadline" binding:"required" format:"date" example:"2027-01-01"`
	WorkMode      string `json:"work_mode" binding:"required" enums:"online,onsite,hybrid" example:"online"`
	MinimumAge    int    `json:"minimum_age" binding:"required" minimum:"14" maximum:"100" example:"14"`
	// Must be at least minimum_age.
	MaximumAge int `json:"maximum_age" binding:"required" minimum:"14" maximum:"100" example:"18"`
	// Set both under-18 flags to true when minimum_age is below 18 and false otherwise.
	AcceptUnder18          bool `json:"accept_under_18" example:"true"`
	RequiresParentApproval bool `json:"requires_parent_approval" example:"true"`
}

func (r postingTermsRequest) details(kind entities.JobPostingType) *entities.JobPostingDetails {
	return &entities.JobPostingDetails{
		AgreedHours: r.AgreedHours, OpportunityType: kind, Category: r.Category, Skills: r.Skills, SkillLevel: r.SkillLevel, ApplyDeadline: r.ApplyDeadline,
		WorkMode: r.WorkMode, MinimumAge: r.MinimumAge, MaximumAge: r.MaximumAge,
		AcceptUnder18: r.AcceptUnder18, RequiresParentApproval: r.RequiresParentApproval,
	}
}

type workPostingDetailsRequest struct {
	postingTermsRequest
	OpportunityType *entities.JobPostingType `json:"opportunity_type,omitempty" swaggertype:"string" enums:"work" example:"work"`
	// Gregorian start date. Must be on or after apply_deadline and on or before delivery_deadline.
	StartDate string `json:"start_date" binding:"required" format:"date" example:"2027-01-15"`
	// Gregorian delivery deadline. Must be on or after start_date.
	DeliveryDeadline string `json:"delivery_deadline" binding:"required" format:"date" example:"2027-02-01"`
	// Estimated time to complete the project, in days. Omit to use delivery_deadline minus apply_deadline, or one day when the dates match.
	DurationDays    int      `json:"duration_days,omitempty" minimum:"1" example:"7"`
	Deliverables    []string `json:"deliverables,omitempty" example:"۱۰ پست,۱۰ استوری"`
	DeliveryFormats []string `json:"delivery_formats,omitempty" example:"PNG,PSD"`
	// Collaboration budget in whole toman.
	BudgetToman int64 `json:"budget_toman" binding:"required" minimum:"1" example:"2400000"`
} // @name general.workPostingDetailsRequest

type internshipPostingDetailsRequest struct {
	postingTermsRequest
	OpportunityType *entities.JobPostingType  `json:"opportunity_type,omitempty" swaggertype:"string" enums:"internship" example:"internship"`
	Internship      *entities.InternshipTerms `json:"internship" binding:"required"`
} // @name general.internshipPostingDetailsRequest

type saveWorkPostingRequest struct {
	Title string `json:"title" binding:"required,max=255" example:"طراحی پست‌های پاییز"`
	// Required work description. Maximum 50,000 bytes.
	Description string                     `json:"description" binding:"required" example:"طراحی ده پست اینستاگرامی با حال‌وهوای پاییزی و هماهنگ با هویت برند."`
	Details     *workPostingDetailsRequest `json:"details" binding:"required"`
} // @name general.saveWorkPostingRequest

type saveInternshipPostingRequest struct {
	Title string `json:"title" binding:"required,max=255" example:"کارآموزی تولید محتوا"`
	// Defaults to internship responsibilities when omitted or blank. Maximum 50,000 bytes.
	Description string                           `json:"description,omitempty" example:""`
	Details     *internshipPostingDetailsRequest `json:"details" binding:"required"`
} // @name general.saveInternshipPostingRequest

func bindJobPosting(ctx *gin.Context, kind entities.JobPostingType) (usecase.SaveJobPosting, error) {
	return decodePostingInput(controllers.StrictJSONDecoder(ctx, maxPostingJSONBytes), kind)
}

const maxPostingJSONBytes = 128 * 1024

func decodePostingInput(decoder *json.Decoder, kind entities.JobPostingType) (usecase.SaveJobPosting, error) {
	if kind == entities.WorkPosting {
		var request saveWorkPostingRequest
		if err := decodeJobPosting(decoder, &request); err != nil {
			return usecase.SaveJobPosting{}, err
		}
		if request.Details == nil {
			return usecase.SaveJobPosting{}, exceptions.NewFieldError("details", "postingDetailsRequired")
		}
		if request.Details.OpportunityType != nil && *request.Details.OpportunityType != kind {
			return usecase.SaveJobPosting{}, exceptions.NewFieldError("opportunity_type", "expectedWorkPosting")
		}
		details := request.Details.details(kind)
		details.StartDate = request.Details.StartDate
		details.BudgetToman = request.Details.BudgetToman
		details.DeliveryDeadline = request.Details.DeliveryDeadline
		details.DurationDays = request.Details.DurationDays
		details.Deliverables = request.Details.Deliverables
		details.DeliveryFormats = request.Details.DeliveryFormats
		return usecase.SaveJobPosting{Title: request.Title, Description: request.Description, Details: details}, nil
	}

	var request saveInternshipPostingRequest
	if err := decodeJobPosting(decoder, &request); err != nil {
		return usecase.SaveJobPosting{}, err
	}
	if request.Details == nil {
		return usecase.SaveJobPosting{}, exceptions.NewFieldError("details", "postingDetailsRequired")
	}
	if request.Details.OpportunityType != nil && *request.Details.OpportunityType != kind {
		return usecase.SaveJobPosting{}, exceptions.NewFieldError("opportunity_type", "expectedInternshipPosting")
	}
	details := request.Details.details(kind)
	details.Internship = request.Details.Internship
	return usecase.SaveJobPosting{Title: request.Title, Description: request.Description, Details: details}, nil
}

func decodeJobPosting(decoder *json.Decoder, request any) error {
	if err := decoder.Decode(request); err != nil {
		return exceptions.NewBindingError(err)
	}
	if err := decoder.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		return exceptions.NewFieldError("body", "singlePostingJSON")
	}
	return nil
}
