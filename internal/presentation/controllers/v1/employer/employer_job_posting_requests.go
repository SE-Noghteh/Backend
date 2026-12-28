package employer

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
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

type workPostingDetails struct {
	Category string `json:"category" binding:"required" maxLength:"200"`
	// Select distinct skill names exactly as returned by GET /v1/skills. Up to 30 selections.
	Skills           []string                 `json:"skills,omitempty" example:"طراحی پست و استوری,طراحی رابط کاربری"`
	ExpectedOutput   string                   `json:"expected_output" binding:"required" maxLength:"5000"`
	DeliveryFormat   string                   `json:"delivery_format,omitempty" maxLength:"1000"`
	ApplyDeadline    string                   `json:"apply_deadline" binding:"required" format:"date"`
	StartDate        string                   `json:"start_date" binding:"required" format:"date"`
	DeliveryDeadline string                   `json:"delivery_deadline" binding:"required" format:"date"`
	ReleaseMode      entities.WorkReleaseMode `json:"release_mode,omitempty" enums:"per_version,end"`
	BudgetToman      int64                    `json:"budget_toman" binding:"required" minimum:"1"`
	MinimumAge       int                      `json:"minimum_age,omitempty" minimum:"14" maximum:"100"`
	MaximumAge       int                      `json:"maximum_age,omitempty" minimum:"14" maximum:"100"`
}

type workPostingVersionRequest struct {
	Title              string `json:"title" binding:"required" maxLength:"200"`
	Description        string `json:"description" binding:"required" maxLength:"5000"`
	AcceptanceCriteria string `json:"acceptance_criteria" binding:"required" maxLength:"5000"`
	DeliveryDate       string `json:"delivery_date" binding:"required" format:"date"`
	PaymentPercent     *int   `json:"payment_percent" binding:"required" minimum:"0" maximum:"100"`
}

type workPostingDetailsRequest struct {
	workPostingDetails
	// Omit for one final delivery. Explicit versions must have shares totaling 100.
	Versions []workPostingVersionRequest `json:"versions,omitempty"`
	// Compatibility with the original work posting form.
	OpportunityType        *entities.JobPostingType   `json:"opportunity_type,omitempty" swaggerignore:"true"`
	WorkMode               string                     `json:"work_mode,omitempty" swaggerignore:"true"`
	SkillLevel             entities.PostingSkillLevel `json:"skill_level,omitempty" swaggerignore:"true"`
	AgreedHours            *int                       `json:"agreed_hours,omitempty" swaggerignore:"true"`
	AcceptUnder18          bool                       `json:"accept_under_18,omitempty" swaggerignore:"true"`
	RequiresParentApproval bool                       `json:"requires_parent_approval,omitempty" swaggerignore:"true"`
	DurationDays           int                        `json:"duration_days,omitempty" swaggerignore:"true"`
	Deliverables           []string                   `json:"deliverables,omitempty" swaggerignore:"true"`
	DeliveryFormats        []string                   `json:"delivery_formats,omitempty" swaggerignore:"true"`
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
		d := request.Details
		details := &entities.JobPostingDetails{
			OpportunityType: kind, Category: d.Category, Skills: d.Skills, WorkMode: d.WorkMode,
			SkillLevel: d.SkillLevel, AgreedHours: d.AgreedHours, MinimumAge: d.MinimumAge,
			MaximumAge: d.MaximumAge, AcceptUnder18: d.AcceptUnder18, RequiresParentApproval: d.RequiresParentApproval,
			ApplyDeadline: d.ApplyDeadline, StartDate: d.StartDate, DeliveryDeadline: d.DeliveryDeadline,
			BudgetToman: d.BudgetToman, ReleaseMode: d.ReleaseMode, DurationDays: d.DurationDays, Deliverables: d.Deliverables, DeliveryFormats: d.DeliveryFormats,
			ExpectedOutput: d.ExpectedOutput, DeliveryFormat: d.DeliveryFormat,
		}
		issues := &domainerrors.JobPostingValidationError{}
		for i, version := range d.Versions {
			if version.PaymentPercent == nil {
				issues.AddError(fmt.Sprintf("details.versions[%d].payment_percent", i), "postingVersionShare")
				continue
			}
			details.Versions = append(details.Versions, entities.WorkVersionInput{
				Title: version.Title, Description: version.Description, AcceptanceCriteria: version.AcceptanceCriteria,
				DeliveryDate: version.DeliveryDate, PaymentPercent: *version.PaymentPercent,
			})
		}
		if len(issues.FieldErrors) > 0 {
			return usecase.SaveJobPosting{}, issues
		}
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
		if _, isWork := request.(*saveWorkPostingRequest); isWork {
			var field *json.UnmarshalTypeError
			if errors.As(err, &field) && field.Field != "" {
				return exceptions.NewFieldError(field.Field, "postingFieldType")
			}
			return exceptions.NewFieldError("body", "invalidJSON")
		}
		return exceptions.NewBindingError(err)
	}
	if err := decoder.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		return exceptions.NewFieldError("body", "singlePostingJSON")
	}
	return nil
}
