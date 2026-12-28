package shared

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
)

type WorkAgreementSummaryResponse struct {
	ID     uint64                       `json:"id"`
	Title  string                       `json:"title"`
	Status entities.WorkAgreementStatus `json:"status"`
}

type WorkDetailsResponse struct {
	WorkAgreementSummaryResponse
	Terms          *WorkTermsResponse `json:"terms,omitempty"`
	DeliveryPlan   *WorkPlanResponse  `json:"delivery_plan,omitempty"`
	Chat           *WorkChatLinks     `json:"chat,omitempty"`
	ExpectedOutput string             `json:"expected_output,omitempty"`
	DeliveryFormat string             `json:"delivery_format,omitempty"`
}

type WorkAgreementResponse struct {
	WorkDetailsResponse
	Actions           []WorkActionResponse   `json:"actions"`
	FinalApprovals    *WorkApprovalsResponse `json:"final_approvals,omitempty"`
	CollaborationPath string                 `json:"collaboration_path,omitempty"`
}

type WorkCollaborationResponse struct {
	WorkDetailsResponse
	Actions        []WorkActionResponse   `json:"actions"`
	Funding        *WorkFundingResponse   `json:"funding,omitempty"`
	CurrentVersion int                    `json:"current_version,omitempty"`
	Deliveries     []WorkDeliveryResponse `json:"deliveries,omitempty"`
	HeldToman      int64                  `json:"held_toman,omitempty"`
	ReleasedToman  int64                  `json:"released_toman,omitempty"`
}

type WorkChatLinks struct {
	HistoryPath   string `json:"history_path"`
	WebSocketPath string `json:"websocket_path,omitempty"`
}

type WorkActionResponse struct {
	Name   entities.WorkAction `json:"name"`
	Method string              `json:"method" enums:"PUT,POST"`
	Path   string              `json:"path"`
}

type WorkTermsResponse struct {
	AmountToman            int64  `json:"amount_toman"`
	StartDate              string `json:"start_date" format:"date"`
	DeliveryDeadline       string `json:"delivery_deadline" format:"date"`
	RequiresParentApproval bool   `json:"requires_parent_approval"`
}

type WorkPlanResponse struct {
	Revision         int                           `json:"revision"`
	Versions         []entities.WorkVersionInput   `json:"versions"`
	Decision         string                        `json:"decision,omitempty"`
	ApprovedVersions []int                         `json:"approved_versions,omitempty"`
	Comments         []entities.WorkVersionComment `json:"comments,omitempty"`
}

type WorkApprovalsResponse struct {
	Employer  bool `json:"employer"`
	JobSeeker bool `json:"job_seeker"`
}

type WorkFundingResponse struct {
	TopUpPath          string `json:"top_up_path"`
	WalletBalanceToman int64  `json:"wallet_balance_toman"`
	ShortfallToman     int64  `json:"shortfall_toman"`
}

type WorkDeliveryResponse struct {
	Version       int                     `json:"version"`
	Approved      bool                    `json:"approved"`
	ReleasedToman int64                   `json:"released_toman,omitempty"`
	Submission    *WorkSubmissionResponse `json:"submission,omitempty"`
}

type WorkSubmissionResponse struct {
	Attempt     int                    `json:"attempt"`
	Decision    string                 `json:"decision,omitempty"`
	Comment     string                 `json:"comment,omitempty"`
	Attachments []WorkEvidenceResponse `json:"attachments"`
}

type WorkEvidenceResponse struct {
	ID           uint64 `json:"id"`
	Name         string `json:"name"`
	DownloadPath string `json:"download_path"`
}

type WorkRatingResponse struct {
	Role    enums.AccountRole `json:"role"`
	Score   int               `json:"score"`
	Comment string            `json:"comment,omitempty"`
}

func workSummary(agreement *entities.WorkAgreement) WorkAgreementSummaryResponse {
	return WorkAgreementSummaryResponse{ID: agreement.ID, Title: agreement.Title, Status: agreement.Status}
}

func workResponsePath(role enums.AccountRole, id uint64, collection string) string {
	var prefix string
	switch role {
	case enums.RoleIndividualEmployer, enums.RoleLegalEmployer:
		prefix = "/v1/employer"
	case enums.RoleJobSeeker:
		prefix = "/v1/job-seekers"
	case enums.RoleParent:
		prefix = "/v1/parents"
	case enums.RoleAdmin:
		prefix = "/v1/admin"
	default:
		return ""
	}
	return fmt.Sprintf("%s/%s/%d", prefix, collection, id)
}

func workSubmissionPath(base string, version, attempt int) string {
	return fmt.Sprintf("%s/versions/%d/submissions/%d", base, version, attempt)
}

func workActionResponse(name entities.WorkAction, base string, work *entities.WorkCollaborationView) (WorkActionResponse, bool) {
	action := WorkActionResponse{Name: name, Method: http.MethodPut}
	switch name {
	case entities.SubmitWorkTerms:
		action.Path = base + "/terms"
	case entities.ApproveWorkTerms:
		action.Path = base + "/terms/approval"
	case entities.CancelWorkTerms:
		action.Path = base + "/terms/cancellation"
	case entities.SubmitWorkPlan:
		action.Path = base + "/delivery-plan"
	case entities.ReviewWorkPlan:
		action.Path = base + "/delivery-plan/review"
	case entities.ApproveWorkFinal:
		action.Path = base + "/final-approval"
	case entities.DecideWorkParent:
		action.Path = base + "/parent-decision"
	case entities.FundWorkContract:
		id := base[strings.LastIndex(base, "/")+1:]
		action.Method, action.Path = http.MethodPost, "/v1/employer/finance/contracts/"+id+"/fund"
	case entities.SubmitWorkVersion:
		action.Path = workSubmissionPath(base, work.CurrentVersion, work.NextAttempt)
	case entities.ReviewWorkVersion:
		delivery := work.Deliveries[work.CurrentVersion-1]
		submission := delivery.Submissions[len(delivery.Submissions)-1]
		action.Path = workSubmissionPath(base, delivery.Version, submission.Attempt) + "/review"
	case entities.RateWork:
		action.Method, action.Path = http.MethodPost, base+"/ratings"
	default:
		return action, false
	}
	return action, true
}

func workDetails(agreement *entities.WorkAgreement, role enums.AccountRole) WorkDetailsResponse {
	work := agreement.Work
	response := WorkDetailsResponse{WorkAgreementSummaryResponse: workSummary(agreement), ExpectedOutput: work.ExpectedOutput, DeliveryFormat: work.DeliveryFormat}
	switch role {
	case enums.RoleIndividualEmployer, enums.RoleLegalEmployer, enums.RoleJobSeeker:
		base := workResponsePath(role, agreement.ID, "work-agreements")
		response.Chat = &WorkChatLinks{HistoryPath: base + "/chat/messages"}
		if agreement.Active {
			response.Chat.WebSocketPath = base + "/chat/ws"
		}
	}
	if terms := work.Terms; terms != nil {
		response.Terms = &WorkTermsResponse{
			AmountToman: terms.AmountToman, StartDate: terms.StartDate, DeliveryDeadline: terms.DeliveryDeadline,
			RequiresParentApproval: terms.RequiresParentApproval,
		}
	}
	if count := len(work.DeliveryPlans); count > 0 {
		plan := work.DeliveryPlans[count-1]
		response.DeliveryPlan = &WorkPlanResponse{
			Revision: plan.Revision, Versions: plan.Versions, Decision: plan.Decision, Comments: plan.Comments, ApprovedVersions: plan.ApprovedVersions,
		}
	}
	return response
}

func workActions(agreement *entities.WorkAgreement, base string) []WorkActionResponse {
	actions := make([]WorkActionResponse, 0, len(agreement.AllowedActions))
	for _, name := range agreement.AllowedActions {
		if name == string(entities.EditWorkPosting) {
			actions = append(actions, WorkActionResponse{Name: entities.EditWorkPosting, Method: http.MethodPut,
				Path: fmt.Sprintf("/v1/employer/job-postings/%d", agreement.JobPostingID)})
			continue
		}
		if action, ok := workActionResponse(entities.WorkAction(name), base, agreement.Work); ok {
			actions = append(actions, action)
		}
	}
	return actions
}

func respondWorkAgreement(ctx *gin.Context, status int, agreement *entities.WorkAgreement, err error) {
	if err != nil {
		respondJobApplication(ctx, status, nil, err)
		return
	}
	role := workAgreementRole(ctx)
	response := WorkAgreementResponse{WorkDetailsResponse: workDetails(agreement, role)}
	if agreement.HasWorkCollaboration() {
		response.Actions = []WorkActionResponse{}
		if role != enums.RoleParent {
			response.CollaborationPath = workResponsePath(role, agreement.ID, "work-collaborations")
		}
	} else {
		response.Actions = workActions(agreement, workResponsePath(role, agreement.ID, "work-agreements"))
	}
	if agreement.Status == entities.AwaitingWorkFinalApproval || agreement.Status == entities.AwaitingParentApproval {
		response.FinalApprovals = &WorkApprovalsResponse{
			Employer: agreement.Work.EmployerApprovedAt != nil, JobSeeker: agreement.Work.JobSeekerApprovedAt != nil,
		}
	}
	respondJobApplication(ctx, status, response, nil)
}

func respondWorkCollaboration(ctx *gin.Context, status int, agreement *entities.WorkAgreement, err error) {
	if err != nil {
		respondJobApplication(ctx, status, nil, err)
		return
	}
	if !agreement.HasWorkCollaboration() {
		respondJobApplication(ctx, status, nil, domainerrors.ErrAgreementNotFound)
		return
	}
	role := workAgreementRole(ctx)
	work := agreement.Work
	base := workResponsePath(role, agreement.ID, "work-collaborations")
	response := WorkCollaborationResponse{
		WorkDetailsResponse: workDetails(agreement, role),
		Actions:             workActions(agreement, base), CurrentVersion: work.CurrentVersion,
		HeldToman: agreement.HeldAmountToman, ReleasedToman: work.ReleasedToman,
	}
	if work.FundingShortfallToman != nil {
		response.Funding = &WorkFundingResponse{
			WalletBalanceToman: *work.WalletBalanceToman, ShortfallToman: *work.FundingShortfallToman, TopUpPath: entities.FinanceTopUpPath,
		}
	}

	for _, delivery := range work.Deliveries {
		item := WorkDeliveryResponse{
			Version: delivery.Version, Approved: delivery.ApprovedAt != nil, ReleasedToman: delivery.ReleasedToman,
		}
		if count := len(delivery.Submissions); count > 0 {
			submission := delivery.Submissions[count-1]
			item.Submission = &WorkSubmissionResponse{
				Attempt: submission.Attempt, Decision: submission.Decision, Comment: submission.Comment,
				Attachments: make([]WorkEvidenceResponse, 0, len(submission.Attachments)),
			}
			for _, attachment := range submission.Attachments {
				item.Submission.Attachments = append(item.Submission.Attachments, WorkEvidenceResponse{
					ID: attachment.ID, Name: attachment.Name,
					DownloadPath: fmt.Sprintf("%s/attachments/%d", workSubmissionPath(base, delivery.Version, submission.Attempt), attachment.ID),
				})
			}
		}
		response.Deliveries = append(response.Deliveries, item)
	}
	respondJobApplication(ctx, status, response, nil)
}
