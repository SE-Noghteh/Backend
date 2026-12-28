package exceptions

type InternshipFieldError struct {
	FieldKey string `json:"field_key" example:"payment_percent"`
	StageID  string `json:"stage_id,omitempty" example:"first-draft"`
	Reason   string `json:"reason" example:"stage percentages must sum to 100"`
}

func (e *InternshipFieldError) Error() string { return e.Reason }
