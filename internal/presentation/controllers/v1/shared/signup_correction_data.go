package shared

import (
	"encoding/json"
	"slices"
	"strconv"

	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/valueobjects"
)

func signupCorrectionData(role enums.AccountRole, form map[string][]string) (map[string]json.RawMessage, error) {
	data := make(map[string]json.RawMessage)
	if values, ok := form["data"]; ok {
		if len(values) != 1 || len(values[0]) > 64*1024 || json.Unmarshal([]byte(values[0]), &data) != nil || data == nil {
			return nil, domainerrors.ErrInvalidSignup
		}
	}
	fields, _ := valueobjects.SignupFields(role)
	birthParts := make(map[string]int, 3)
	for field, values := range form {
		if field == "data" || field == "correction_attempts" {
			continue
		}
		if len(values) == 0 || (len(values) != 1 && field != "activities" && field != "interests") {
			return nil, domainerrors.ErrInvalidSignup
		}
		if _, exists := data[field]; exists {
			return nil, domainerrors.ErrInvalidSignup
		}
		if role == enums.RoleParent && field == "code" {
			// The signup invitation has already been consumed. The bearer token identifies the account.
			continue
		}
		if role == enums.RoleParent && field == "consent_accepted" {
			accepted, err := strconv.ParseBool(values[0])
			if err != nil || !accepted {
				return nil, domainerrors.ErrInvalidSignup
			}
			continue
		}
		if field == "birth_year" || field == "birth_month" || field == "birth_day" {
			part, err := strconv.Atoi(values[0])
			if !slices.Contains(fields, "birth_date") || err != nil {
				return nil, domainerrors.ErrInvalidSignup
			}
			birthParts[field] = part
			continue
		}
		if !slices.Contains(fields, field) && field != "password" && field != "phone" {
			return nil, domainerrors.ErrInvalidSignup
		}

		var value any = values[0]
		switch field {
		case "interests", "activities":
			value = values
		case "has_legal_guardian", "has_tax_file", "requires_activity_license":
			boolean, err := strconv.ParseBool(values[0])
			if err != nil {
				return nil, domainerrors.ErrInvalidSignup
			}
			value = boolean
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		data[field] = encoded
	}
	if len(birthParts) > 0 {
		if _, exists := data["birth_date"]; exists || len(birthParts) != 3 {
			return nil, domainerrors.ErrInvalidSignup
		}
		birth := valueobjects.JalaliDate{Year: birthParts["birth_year"], Month: birthParts["birth_month"], Day: birthParts["birth_day"]}
		encoded, err := json.Marshal(birth)
		if err != nil {
			return nil, err
		}
		data["birth_date"] = encoded
	}
	return data, nil
}
