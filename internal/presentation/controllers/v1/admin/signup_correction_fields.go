package admin

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/domain/valueobjects"
	"zedlancer/backend/internal/presentation/controllers"
)

type SignupCorrectionField struct {
	Field           string   `json:"field" example:"birth_date"`
	LabelEN         string   `json:"label_en" example:"Date of birth"`
	LabelFA         string   `json:"label_fa" example:"تاریخ تولد شمسی"`
	Reviewable      bool     `json:"reviewable" example:"true"`
	IsFile          bool     `json:"is_file" example:"false"`
	MultipartFields []string `json:"multipart_fields,omitempty"`
}

type SignupCorrectionFieldsResponse struct {
	JobSeeker          []SignupCorrectionField `json:"job_seeker"`
	Parent             []SignupCorrectionField `json:"parent"`
	IndividualEmployer []SignupCorrectionField `json:"individual_employer"`
	LegalEmployer      []SignupCorrectionField `json:"legal_employer"`
}

var signupCorrectionLabels = map[string]struct {
	en string
	fa string
}{
	"first_name":                   {"First name", "نام"},
	"last_name":                    {"Last name", "نام خانوادگی"},
	"father_name":                  {"Father’s name", "نام پدر"},
	"national_code":                {"National ID number", "کد ملی"},
	"province":                     {"Province", "استان"},
	"city":                         {"City", "شهر"},
	"address":                      {"Address", "نشانی"},
	"postal_code":                  {"Postal code", "کد پستی"},
	"birth_date":                   {"Date of birth", "تاریخ تولد شمسی"},
	"gender":                       {"Gender", "جنسیت"},
	"interests":                    {"Interests", "علاقه‌مندی‌ها"},
	"relationship":                 {"Relationship to the job seeker", "نسبت با کارجو"},
	"business_name":                {"Business name", "نام کسب‌وکار"},
	"business_activity":            {"Business activity", "حوزهٔ فعالیت کسب‌وکار"},
	"website":                      {"Website or social page", "وب‌سایت یا صفحهٔ اجتماعی"},
	"has_legal_guardian":           {"Has a legal guardian", "دارای سرپرست قانونی"},
	"email":                        {"Email address", "ایمیل"},
	"company_name":                 {"Registered company or organization name", "نام ثبت‌شدهٔ شرکت یا سازمان"},
	"legal_entity_type":            {"Legal entity type", "نوع شخصیت حقوقی"},
	"company_national_id":          {"Company national ID", "شناسهٔ ملی شرکت"},
	"registration_number":          {"Registration number", "شمارهٔ ثبت"},
	"economic_code":                {"Economic code", "کد اقتصادی"},
	"representative_first_name":    {"Representative’s first name", "نام نماینده"},
	"representative_last_name":     {"Representative’s last name", "نام خانوادگی نماینده"},
	"representative_position":      {"Representative’s position or authority", "سمت یا اختیار نماینده"},
	"representative_gender":        {"Representative’s gender", "جنسیت نماینده"},
	"representative_national_code": {"Representative’s national ID number", "کد ملی نماینده"},
	"has_tax_file":                 {"Has a tax file", "دارای پروندهٔ مالیاتی"},
	"activities":                   {"Areas of activity", "حوزه‌های فعالیت"},
	"requires_activity_license":    {"Activity requires a license", "فعالیت نیازمند مجوز است"},
	"identity_document":            {"Identity document", "مدرک هویتی"},
	"verification_video":           {"Identity verification video", "ویدیوی احراز هویت"},
	"consent_video":                {"Parent consent video", "ویدیوی رضایت والد"},
	"business_license":             {"Business license", "مجوز کسب‌وکار"},
	"establishment_document":       {"Establishment notice or official gazette", "آگهی تأسیس یا روزنامهٔ رسمی"},
	"activity_license":             {"Activity license", "مجوز فعالیت"},
	"authorization_document":       {"Power of attorney", "وکالت‌نامه"},
	"password":                     {"Password", "رمز عبور"},
}

func correctionFieldsForRole(role enums.AccountRole) []SignupCorrectionField {
	fields, documents := valueobjects.SignupFields(role)
	label := func(name string, isFile, reviewable bool) SignupCorrectionField {
		names := signupCorrectionLabels[name]
		field := SignupCorrectionField{
			Field: name, LabelEN: names.en, LabelFA: names.fa,
			Reviewable: reviewable, IsFile: isFile,
		}
		if name == "birth_date" {
			field.MultipartFields = []string{"birth_year", "birth_month", "birth_day"}
		}
		return field
	}

	result := make([]SignupCorrectionField, 0, len(fields)+len(documents)+1)
	for _, field := range fields {
		result = append(result, label(field, false, true))
	}
	for _, document := range documents {
		result = append(result, label(document, true, true))
	}
	return append(result, label("password", false, false))
}

// SignupCorrectionFields godoc
// @Summary List editable signup fields for all account types
// @Description Returns English and Persian labels for the job seeker, parent, individual employer and legal employer forms. Use field as the field_issues key when reviewable is true. multipart_fields lists the separate inputs for a date of birth.
// @Tags Admin
// @Security BearerAuth
// @Produce json
// @Success 200 {object} SignupCorrectionFieldsResponse
// @Failure 401,500 {object} controllers.ErrorResponse
// @Router /admin/signup-correction-fields [get]
func (c *AdminController) SignupCorrectionFields(ctx *gin.Context) {
	controllers.RespondJSON(ctx, http.StatusOK, SignupCorrectionFieldsResponse{
		JobSeeker:          correctionFieldsForRole(enums.RoleJobSeeker),
		Parent:             correctionFieldsForRole(enums.RoleParent),
		IndividualEmployer: correctionFieldsForRole(enums.RoleIndividualEmployer),
		LegalEmployer:      correctionFieldsForRole(enums.RoleLegalEmployer),
	})
}
