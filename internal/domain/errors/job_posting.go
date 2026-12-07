package domainerrors

import "errors"

var (
	ErrEmployerNotApproved       = errors.New("employer verification is not approved")
	ErrInvalidJobPosting         = errors.New("invalid job posting")
	ErrJobPostingNotFound        = errors.New("job posting not found")
	ErrInvalidJobSeekerSkills    = errors.New("invalid job seeker skills")
	ErrInvalidOpportunityFilters = errors.New("invalid opportunity filters")
	ErrInsufficientWalletBalance = errors.New("insufficient employer wallet balance")
	ErrJobPostingNotPublishable  = errors.New("job posting cannot be published")
	ErrInvalidPublicationKey     = errors.New("invalid publication idempotency key")
	ErrPublicationKeyConflict    = errors.New("publication idempotency key already used with different data")
)
