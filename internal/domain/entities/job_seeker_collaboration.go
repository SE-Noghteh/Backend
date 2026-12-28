package entities

type JobSeekerCollaborationTab string

const (
	CollaborationTabAll       JobSeekerCollaborationTab = "all"
	CollaborationTabActive    JobSeekerCollaborationTab = "active"
	CollaborationTabCompleted JobSeekerCollaborationTab = "completed"
	CollaborationTabCancelled JobSeekerCollaborationTab = "cancelled"
)

type JobSeekerCollaboration struct {
	ContractID       uint64                `json:"contract_id"`
	VersionedWork    bool                  `json:"versioned_work,omitempty"`
	JobPostingID     uint64                `json:"job_posting_id"`
	Title            string                `json:"title"`
	EmployerName     string                `json:"employer_name"`
	OpportunityType  JobPostingType        `json:"opportunity_type"`
	DeliveryDeadline string                `json:"delivery_deadline,omitempty" format:"date"`
	Status           WorkAgreementStatus   `json:"status"`
	Progress         CollaborationProgress `json:"progress"`
}

type CollaborationProgress struct {
	CompletedSteps int `json:"completed_steps" minimum:"0" maximum:"6"`
	TotalSteps     int `json:"total_steps" example:"6"`
}

// Progress represents workflow stages, not work completed by the job seeker.
func (a JobSeekerCollaboration) WithProgress() JobSeekerCollaboration {
	if a.VersionedWork {
		a.Progress.TotalSteps = 6
		switch a.Status {
		case AgreementCompleted:
			a.Progress.CompletedSteps = 6
		case AgreementScheduled, AgreementInProgress:
			a.Progress.CompletedSteps = 4
		case AwaitingWorkFunding:
			a.Progress.CompletedSteps = 3
		case AwaitingParentApproval, AwaitingWorkFinalApproval, AgreementParentRejected:
			a.Progress.CompletedSteps = 2
		case AwaitingWorkPlan, AwaitingWorkPlanReview:
			a.Progress.CompletedSteps = 1
		}
		return a
	}
	a.Progress.TotalSteps = 5
	switch a.Status {
	case AgreementCompleted:
		a.Progress.CompletedSteps = 5
	case AgreementScheduled, AgreementInProgress:
		a.Progress.CompletedSteps = 3
	case AwaitingEmployerPayment, AwaitingInternshipSignatures:
		a.Progress.CompletedSteps = 2
	case AwaitingSeekerApproval, AwaitingParentApproval, AwaitingInternshipRevisions, AgreementSeekerRejected, AgreementParentRejected, AgreementCancelled:
		a.Progress.CompletedSteps = 1
	}
	return a
}

type JobSeekerCollaborationFilters struct {
	Tab    JobSeekerCollaborationTab `form:"tab"`
	Limit  int                       `form:"limit,default=20" binding:"min=1,max=100"`
	Offset int                       `form:"offset" binding:"min=0"`
}

type JobSeekerCollaborationPage struct {
	Data        []JobSeekerCollaboration `json:"data"`
	Total       int64                    `json:"total"`
	ActiveCount int64                    `json:"active_count"`
	Limit       int                      `json:"limit"`
	Offset      int                      `json:"offset"`
}
