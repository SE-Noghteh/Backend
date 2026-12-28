package persistence_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"gorm.io/gorm"

	"zedlancer/backend/internal/application/service"
	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/domain/valueobjects"
	"zedlancer/backend/internal/infrastructure/media"
	"zedlancer/backend/internal/infrastructure/persistence"
	"zedlancer/backend/internal/infrastructure/persistence/models"
	"zedlancer/backend/internal/infrastructure/persistence/repositories/postgres"
	"zedlancer/backend/internal/infrastructure/security"
	employerapi "zedlancer/backend/internal/presentation/controllers/v1/employer"
	"zedlancer/backend/internal/presentation/controllers/v1/general"
	"zedlancer/backend/internal/presentation/routes"
	"zedlancer/backend/wire"
)

func TestPostgresInternshipCapacityAndDelivery(t *testing.T) {
	for _, scenario := range []struct {
		name       string
		mode       entities.InternshipPaymentMode
		partial    bool
		seatReused bool
	}{
		{"per_stage", entities.InternshipPerStage, false, false},
		{"end", entities.InternshipEnd, false, false},
		{"end_partial", entities.InternshipEnd, true, false},
		{"late_payment_with_no_seat", entities.InternshipEnd, false, true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			checkInternshipCapacityAndDelivery(t, scenario.mode, scenario.partial, scenario.seatReused)
		})
	}
}

func checkInternshipCapacityAndDelivery(t *testing.T, mode entities.InternshipPaymentMode, partial, seatReused bool) {
	t.Helper()
	if os.Getenv("RUN_POSTGRES_INTEGRATION") != "1" {
		t.Skip("set RUN_POSTGRES_INTEGRATION=1")
	}
	if err := godotenv.Load("../../../.env"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	db := persistence.NewPostgresDatabase()
	now := time.Now().In(entities.AgreementTimeZone())
	start := now.AddDate(0, 0, 2).Format(time.DateOnly)
	end := now.AddDate(0, 2, 2).Format(time.DateOnly)
	employer := models.EmployerModel{Type: enums.EmployerIndividual}
	if err := db.Create(&employer).Error; err != nil {
		t.Fatal(err)
	}
	posting := models.JobPostingModel{Title: "Internship", EmployerID: employer.ID, Status: "published"}
	var seekerIDs []uint64
	t.Cleanup(func() {
		for _, cleanup := range []struct {
			sql string
			arg any
		}{
			{"DELETE FROM internship_certificates WHERE contract_id IN (SELECT id FROM work_agreements WHERE job_posting_id = ?)", posting.ID},
			{"DELETE FROM agreement_transfers WHERE contract_id IN (SELECT id FROM work_agreements WHERE job_posting_id = ?)", posting.ID},
			{"DELETE FROM work_payments WHERE work_agreement_id IN (SELECT id FROM work_agreements WHERE job_posting_id = ?)", posting.ID},
			{"DELETE FROM agreement_installments WHERE contract_id IN (SELECT id FROM work_agreements WHERE job_posting_id = ?)", posting.ID},
			{"DELETE FROM agreement_workflows WHERE contract_id IN (SELECT id FROM work_agreements WHERE job_posting_id = ?)", posting.ID},
			{"DELETE FROM work_agreements WHERE job_posting_id = ?", posting.ID},
			{"DELETE FROM job_postings WHERE id = ?", posting.ID},
			{"DELETE FROM job_seekers WHERE id IN ?", seekerIDs},
			{"DELETE FROM employers WHERE id = ?", employer.ID},
		} {
			if err := db.Exec(cleanup.sql, cleanup.arg).Error; err != nil {
				t.Error(err)
			}
		}
	})
	details := entities.JobPostingDetails{OpportunityType: entities.InternshipPosting, ApplyDeadline: start,
		Internship: &entities.InternshipTerms{
			Capacity: 3, DeliveryMode: "staged", PaymentMode: mode, TotalStipendToman: 101, StartDate: start, DurationMonths: 2, EndDate: end, IssuesCertificate: true,
			Stages: []entities.InternshipStage{{ID: "one", Title: "One", Deadline: start, PaymentPercent: 57},
				{ID: "two", Title: "Two", Deadline: end, PaymentPercent: 43}},
		}}
	posting.Details, _ = json.Marshal(details)
	if err := db.Create(&posting).Error; err != nil {
		t.Fatal(err)
	}
	applications := postgres.NewJobApplicationRepository(db)
	contracts := postgres.NewWorkAgreementRepository(db)
	public := postgres.NewJobPostingRepository(db)
	owner := entities.AgreementActor{ID: employer.ID, Role: enums.RoleIndividualEmployer}
	var applicants []*entities.JobApplication
	birth, err := valueobjects.JalaliFromGregorian(now.AddDate(-20, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	for range 4 {
		phone, national, err := fixtureIdentity()
		if err != nil {
			t.Fatal(err)
		}
		row := models.JobSeekerModel{Phone: phone, NationalCode: national, FirstName: "Intern", LastName: "Test",
			BirthDate: birth.String(), City: "تهران", Gender: "male", Interests: []enums.Interest{enums.InterestDesign}, PhoneVerifiedAt: now}
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
		seekerIDs = append(seekerIDs, row.ID)
		application, err := applications.Submit(ctx, row.ID, posting.ID, "")
		if err != nil {
			t.Fatal(err)
		}
		applicants = append(applicants, application)
	}
	type decisionResult struct {
		application *entities.JobApplication
		err         error
	}
	results := make(chan decisionResult, len(applicants))
	var group sync.WaitGroup
	for _, application := range applicants {
		group.Go(func() {
			result, err := applications.Decide(ctx, employer.ID, application.ID, entities.JobApplicationNegotiating)
			results <- decisionResult{result, err}
		})
	}
	group.Wait()
	close(results)
	var accepted []*entities.JobApplication
	for result := range results {
		if result.err == nil {
			accepted = append(accepted, result.application)
		} else if !errors.Is(result.err, domainerrors.ErrInternshipCapacity) {
			t.Fatal(result.err)
		}
	}
	if len(accepted) != 3 {
		t.Fatalf("accepted %d out of four applications", len(accepted))
	}
	opportunity, err := public.FindPublishedOpportunity(ctx, posting.ID)
	if err != nil || opportunity.AcceptingApplications || opportunity.AmountToman != 101 || *opportunity.RemainingCapacity != 0 {
		t.Fatalf("public opportunity: %+v, %v", opportunity, err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		repo := postgres.NewJobPostingRepository(tx)
		ad, err := repo.FindOwned(ctx, posting.ID, employer.ID, entities.InternshipPosting, true)
		if err != nil {
			return err
		}
		ad.Title = "Updated after acceptance"
		return repo.UpdateOwned(ctx, ad)
	}); err != nil {
		t.Fatal(err)
	}

	expiring := accepted[2]
	for _, decision := range []struct {
		status entities.WorkAgreementStatus
		field  string
	}{
		{entities.AwaitingParentApproval, "parent_decision_deadline"},
		{entities.AwaitingSeekerApproval, "seeker_decision_deadline"},
	} {
		if err := db.Model(&models.WorkAgreementRow{}).Where("id = ?", expiring.ContractID).
			Updates(map[string]any{"status": decision.status, decision.field: now.Add(-time.Hour)}).Error; err != nil {
			t.Fatal(err)
		}
		view, err := contracts.Agreement(ctx, owner, expiring.ContractID)
		if err != nil || view.Status != entities.AgreementExpired {
			t.Fatalf("contract did not expire after %s: %+v, %v", decision.field, view, err)
		}
		opportunity, err := public.FindPublishedOpportunity(ctx, posting.ID)
		if err != nil || !opportunity.AcceptingApplications || *opportunity.RemainingCapacity != 1 {
			t.Fatalf("seat not released after %s: %+v, %v", decision.field, opportunity, err)
		}
	}
	var pending models.JobApplicationModel
	if err := db.Where("job_posting_id = ? AND status = ?", posting.ID, entities.JobApplicationPending).Take(&pending).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := applications.Decide(ctx, employer.ID, pending.ID, entities.JobApplicationNegotiating); err != nil {
		t.Fatalf("acceptance into released seat: %v", err)
	}

	selected := accepted[0]
	intern := entities.AgreementActor{ID: selected.JobSeekerID, Role: enums.RoleJobSeeker}
	other := entities.AgreementActor{ID: accepted[1].JobSeekerID, Role: enums.RoleJobSeeker}
	rerun, err := applications.Decide(ctx, employer.ID, selected.ID, entities.JobApplicationNegotiating)
	if err != nil || rerun.ContractID != selected.ContractID {
		t.Fatalf("accept retry: %+v, %v", rerun, err)
	}
	if view, err := contracts.Agreement(ctx, intern, selected.ContractID); err != nil || view.Title != "Internship" {
		t.Fatalf("posting edit changed the accepted snapshot: %+v, %v", view, err)
	}
	if _, err := contracts.Agreement(ctx, other, selected.ContractID); !errors.Is(err, domainerrors.ErrAgreementNotFound) {
		t.Fatalf("other intern's contract read: %v", err)
	}
	for _, comment := range []entities.InternshipCommentInput{
		{VersionID: 1, FieldKey: "total_stipend_toman", Reason: "Review stipend"},
		{VersionID: 1, FieldKey: "acceptance_criteria", StageID: "two", Reason: "Clarify the expected result"},
	} {
		if _, err := contracts.ApplyWorkflow(ctx, intern, selected.ContractID, entities.CommentInternshipAgreement,
			entities.AgreementCommand{InternshipComment: &comment}); err != nil {
			t.Fatal(err)
		}
	}
	cards, err := contracts.JobSeekerCollaborations(ctx, intern.ID, entities.JobSeekerCollaborationFilters{
		Tab: entities.CollaborationTabActive, Limit: 20,
	})
	if err != nil || cards.Total != 1 || cards.Data[0].Status != entities.AwaitingInternshipRevisions ||
		cards.Data[0].VersionedWork || cards.Data[0].Progress.CompletedSteps != 1 {
		t.Fatalf("internship revision missing from active collaboration cards: %+v, %v", cards, err)
	}
	details.Internship.Stages[1].AcceptanceCriteria = "Include an outcome summary"
	revision := entities.InternshipRevisionInput{VersionID: 1, Title: "Internship", Description: "Negotiated terms", Details: &details,
		Resolutions: []entities.InternshipCommentResolution{{ID: 1, Decision: "rejected", Reason: "Fixed course stipend"}}}
	revise := func() error {
		_, err := contracts.ApplyWorkflow(ctx, owner, selected.ContractID, entities.ReviseInternshipAgreement,
			entities.AgreementCommand{InternshipRevision: &revision})
		return err
	}
	if err := revise(); !errors.Is(err, domainerrors.ErrAgreementConflict) {
		t.Fatalf("revision submitted with an unanswered comment: %v", err)
	}
	revision.Resolutions = append(revision.Resolutions, entities.InternshipCommentResolution{ID: 2, Decision: "amended"})
	if err := revise(); err != nil {
		t.Fatal(err)
	}
	if _, err := contracts.TransitionAgreement(ctx, intern, selected.ContractID, entities.ApproveJobApplication, "", 1); !errors.Is(err, domainerrors.ErrAgreementConflict) {
		t.Fatalf("old revision approval: %v", err)
	}
	agreement, err := contracts.TransitionAgreement(ctx, intern, selected.ContractID, entities.ApproveJobApplication, "", 2)
	if err != nil || agreement.Status != entities.AwaitingInternshipSignatures || agreement.Title != "Internship" {
		t.Fatalf("seeker approved agreement: %+v, %v", agreement, err)
	}
	sign := func(actor entities.AgreementActor) {
		t.Helper()
		if _, err := contracts.ApplyWorkflow(ctx, actor, agreement.ID, entities.SignInternshipAgreement,
			entities.AgreementCommand{Signature: &entities.InternshipSignatureInput{VersionID: 2}}); err != nil {
			t.Fatal(err)
		}
	}
	sign(owner)
	page, err := contracts.InternshipEnrollments(ctx, owner, posting.ID, 20, 0)
	if err != nil || page.Total != 0 {
		t.Fatalf("roster before second signature: %+v, %v", page, err)
	}
	sign(intern)
	page, err = contracts.InternshipEnrollments(ctx, owner, posting.ID, 20, 0)
	if err != nil || page.Total != 1 || page.Data[0].ContractID != agreement.ID {
		t.Fatalf("roster after final signature: %+v, %v", page, err)
	}
	page, err = contracts.InternshipEnrollments(ctx, other, 0, 20, 0)
	if err != nil || page.Total != 0 {
		t.Fatalf("other intern's enrollments: %+v, %v", page, err)
	}
	payment, err := contracts.ReservePayment(ctx, employer.ID, agreement.ID, 0, 0, "fund-internship")
	if err != nil || payment.AmountToman != 101 {
		t.Fatalf("full funding: %+v, %v", payment, err)
	}
	paidAt := payment.ExpiresAt.Add(-time.Minute)
	if seatReused {
		paidAt = now.AddDate(0, 0, -2)
		// The course start passes before the callback arrives, then the employer
		// reduces capacity to the remaining occupied seats.
		if err := db.Model(&models.WorkAgreementRow{}).Where("id = ?", agreement.ID).
			Update("starts_at", now.AddDate(0, 0, -1)).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Transaction(func(tx *gorm.DB) error {
			repo := postgres.NewJobPostingRepository(tx)
			ad, err := repo.FindOwned(ctx, posting.ID, employer.ID, entities.InternshipPosting, true)
			if err != nil {
				return err
			}
			ad.Details, err = json.Marshal(entities.JobPostingDetails{
				OpportunityType: entities.InternshipPosting, ApplyDeadline: start,
				Internship: &entities.InternshipTerms{Capacity: 2},
			})
			if err != nil {
				return err
			}
			return repo.UpdateOwned(ctx, ad)
		}); err != nil {
			t.Fatal(err)
		}
	}
	callback := postgres.NewWorkAgreementRepository(db.Session(&gorm.Session{NowFunc: func() time.Time {
		return payment.ExpiresAt.Add(time.Minute)
	}}))
	confirmed, err := callback.ConfirmPayment(ctx, payment.ID, ports.VerifiedWorkPayment{
		Status: "paid", AmountToman: 101, PaidAt: paidAt, Reference: fmt.Sprint("internship-funding-", agreement.ID),
	})
	want := entities.PaymentHeld
	if seatReused {
		want = entities.PaymentReconciliation
	}
	if err != nil || confirmed.Status != want {
		t.Fatalf("late callback: %+v, %v, want %s", confirmed, err, want)
	}
	if seatReused {
		return
	}
	if err := db.Model(&models.WorkAgreementRow{}).Where("id = ?", agreement.ID).Update("starts_at", now.Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	learning, _, err := contracts.SaveInternshipLearning(ctx, owner, posting.ID, entities.InternshipLearningInput{
		Chapters: []entities.InternshipChapter{{ID: "week-1", Title: "First week"}},
		Lessons: []entities.InternshipLessonInput{{ID: "intro", ChapterID: "week-1", Title: "Introduction", Body: "Welcome",
			Links: []string{"https://example.com/intro"}}},
	})
	if err != nil || learning.Revision != 1 {
		t.Fatalf("save learning content: %+v, %v", learning, err)
	}
	var resourceID uint64
	for _, name := range []string{"one.mp4", "two.webm", "notes.pdf", "handout.docx", "slides.pptx"} {
		resource, err := contracts.SaveInternshipResource(ctx, owner, posting.ID, "intro", entities.InternshipResource{Name: name}, "course/"+name)
		if err != nil {
			t.Fatal(err)
		}
		resourceID = resource.ID
	}
	if _, err := contracts.FindInternshipResource(ctx, other, selected.ContractID, resourceID); !errors.Is(err, domainerrors.ErrAgreementNotFound) {
		t.Fatalf("another applicant accessed a private resource: %v", err)
	}
	if key, err := contracts.FindInternshipResource(ctx, intern, selected.ContractID, resourceID); err != nil || key != "course/slides.pptx" {
		t.Fatalf("private resource lookup: %q, %v", key, err)
	}
	if _, err := contracts.ReadInternshipLesson(ctx, intern, selected.ContractID, "intro"); err != nil {
		t.Fatal(err)
	}
	learning, err = contracts.ReadInternshipLearning(ctx, intern, selected.ContractID)
	if err != nil || learning.Lessons[0].ReadAt == nil || len(learning.Lessons[0].Resources) != 5 {
		t.Fatalf("intern's saved mixed-media lesson: %+v, %v", learning, err)
	}
	learning, err = contracts.ReadInternshipLearning(ctx, owner, posting.ID)
	if err != nil || learning.Lessons[0].ReadAt != nil {
		t.Fatalf("employer's shared course contained private study progress: %+v, %v", learning, err)
	}

	submit := func(stage string) (*entities.AgreementDelivery, error) {
		result, err := contracts.ApplyWorkflow(ctx, intern, agreement.ID, entities.SubmitAgreementDelivery, entities.AgreementCommand{
			Delivery: &entities.AgreementDeliveryInput{StageID: stage, Description: "Activity report"},
		})
		if err != nil {
			return nil, err
		}
		return result.(*entities.AgreementDelivery), nil
	}
	review := func(delivery *entities.AgreementDelivery, decision string) {
		t.Helper()
		if _, err := contracts.ApplyWorkflow(ctx, owner, agreement.ID, entities.DecideAgreementDelivery, entities.AgreementCommand{
			TargetID: delivery.ID, Decision: &entities.AgreementDecisionInput{Decision: decision, Comment: "Review notes"},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := submit("two"); !errors.Is(err, domainerrors.ErrAgreementConflict) {
		t.Fatalf("submitted out of order: %v", err)
	}
	first, err := submit("one")
	if err != nil {
		t.Fatal(err)
	}
	review(first, "request_revision")
	retry, err := submit("one")
	if err != nil || retry.Attempt != 2 {
		t.Fatalf("stage attempts: %+v, %v", retry, err)
	}
	review(retry, "approve")
	extended := now.AddDate(0, 2, 5).Format(time.DateOnly)
	extension, err := contracts.ApplyWorkflow(ctx, intern, agreement.ID, entities.RequestInternshipDeadline, entities.AgreementCommand{
		InternshipDeadline: &entities.InternshipDeadlineInput{ProposedDeadline: extended, Reason: "More time for final delivery"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := contracts.ApplyWorkflow(ctx, owner, agreement.ID, entities.DecideInternshipDeadline, entities.AgreementCommand{
		TargetID:                   extension.(*entities.InternshipDeadlineRequest).ID,
		InternshipDeadlineDecision: &entities.InternshipDeadlineDecision{Decision: "approve"},
	}); err != nil {
		t.Fatal(err)
	}
	admin := entities.AgreementActor{Role: enums.RoleAdmin, Username: "local-test"}
	settle := func(item uint64, amount, refund int64) {
		t.Helper()
		for range 2 {
			if _, err := contracts.ApplyWorkflow(ctx, admin, agreement.ID, entities.RecordAgreementSettlement, entities.AgreementCommand{
				Settlement: &entities.AgreementSettlementInput{Status: "completed", InstallmentID: item,
					Reference: fmt.Sprintf("internship-payout-%d-%d", agreement.ID, item), SeekerAmountToman: amount, EmployerAmountToman: refund},
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	paymentSchedule, err := contracts.PaymentSchedule(ctx, owner, agreement.ID)
	if err != nil {
		t.Fatal(err)
	}
	if partial {
		contracts = postgres.NewWorkAgreementRepository(db.Session(&gorm.Session{NowFunc: func() time.Time {
			return now.AddDate(0, 3, 0)
		}}))
		result, err := contracts.ApplyWorkflow(ctx, owner, agreement.ID, entities.CloseInternshipPartially, entities.AgreementCommand{
			Reason: &entities.AgreementReasonInput{Reason: "Final stage incomplete after the deadline"},
		})
		if err != nil {
			t.Fatal(err)
		}
		closed := result.(*entities.InternshipPartialCompletion)
		if closed.EarnedToman != 57 || closed.RemainingHeldToman != 44 {
			t.Fatalf("partial settlement: %+v", closed)
		}
		settle(paymentSchedule.Installments[0].ID, 57, 0)
		settle(0, 0, 44)
		if _, err := contracts.InternshipCertificate(ctx, intern, agreement.ID); !errors.Is(err, domainerrors.ErrAgreementNotFound) {
			t.Fatalf("certificate after partial completion: %v", err)
		}
		return
	}
	last, err := submit("two")
	if err != nil {
		t.Fatal(err)
	}
	review(last, "approve")
	agreement, err = contracts.Agreement(ctx, intern, agreement.ID)
	if err != nil || agreement.Status != entities.AgreementCompleted || agreement.SettlementStatus != "pending" ||
		agreement.Workflow.InternshipProgress.Percent != 100 || len(agreement.Workflow.Deliveries) != 3 ||
		agreement.Workflow.InternshipProgress.EffectiveEndDate != extended || agreement.PaymentSchedule.FundedToman != 101 {
		t.Fatalf("final agreement: %+v, %v", agreement, err)
	}
	if mode == entities.InternshipPerStage {
		items := agreement.PaymentSchedule.Installments
		if len(items) != 2 || items[0].AmountToman != 57 || items[1].AmountToman != 44 {
			t.Fatalf("unexpected stage amounts: %+v", items)
		}
	}
	for _, item := range agreement.PaymentSchedule.Installments {
		settle(item.ID, item.AmountToman, 0)
	}
	certificate, err := contracts.InternshipCertificate(ctx, intern, agreement.ID)
	if err != nil || certificate.Code == "" || certificate.InternName != "Intern Test" {
		t.Fatalf("certificate after settlement: %+v, %v", certificate, err)
	}
	verification, err := contracts.VerifyInternshipCertificate(ctx, certificate.Code)
	if err != nil || !verification.Valid {
		t.Fatalf("verify certificate: %+v, %v", verification, err)
	}
}

func TestPostgresInternshipPostingWizard(t *testing.T) {
	if os.Getenv("RUN_POSTGRES_INTEGRATION") != "1" {
		t.Skip("set RUN_POSTGRES_INTEGRATION=1")
	}
	if err := godotenv.Load("../../../.env"); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	rollback := errors.New("roll back internship posting fixtures")
	err := persistence.NewPostgresDatabase().Transaction(func(tx *gorm.DB) error {
		employer := models.EmployerModel{Type: enums.EmployerIndividual}
		if err := tx.Create(&employer).Error; err != nil {
			return err
		}
		phone, national, err := fixtureIdentity()
		if err != nil {
			return err
		}
		now := time.Now().In(entities.AgreementTimeZone())
		row := models.IndividualEmployerModel{EmployerID: employer.ID, Phone: phone, NationalCode: national, PhoneVerifiedAt: now,
			FirstName: "Internship", LastName: "Employer", Gender: enums.GenderMale, BirthDate: "1375/01/01",
			Province: enums.ProvinceTehran, City: enums.CityTehran, ReviewStatus: enums.EmployerApproved}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		tokens, err := security.NewJWTManager("internship-test-signing-key-at-least-32-bytes", "test", "test", time.Hour)
		if err != nil {
			return err
		}
		token, err := tokens.IssueEmployerAccessToken(employer.ID, enums.RoleIndividualEmployer, 0)
		if err != nil {
			return err
		}
		uow := persistence.NewUnitOfWork(tx)
		storage := &employerTestStorage{objects: map[string][]byte{}}
		individual := service.NewIndividualEmployerService(uow, nil, nil, tokens, storage, nil)
		legal := service.NewLegalEmployerService(uow, nil, nil, tokens, storage, nil)
		postings := service.NewEmployerJobPostingService(uow, individual, legal, storage, media.NewValidator())
		router := gin.New()
		routes.SetUpRoutes(router, &wire.Application{Controllers: &wire.Controllers{GeneralControllers: &wire.GeneralControllers{
			EmployerJobPostingController: employerapi.NewEmployerJobPostingController(postings),
			OpportunityController:        general.NewOpportunityController(postings),
		}}})
		call := func(method, path, body, key string, want int, out any) {
			t.Helper()
			req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+token.Value)
			req.Header.Set("Content-Type", "application/json")
			if key != "" {
				req.Header.Set("Idempotency-Key", key)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)
			if recorder.Code != want {
				t.Fatalf("%s %s: %d, want %d: %s", method, path, recorder.Code, want, recorder.Body.String())
			}
			if out != nil && json.Unmarshal(recorder.Body.Bytes(), out) != nil {
				t.Fatalf("invalid JSON: %s", recorder.Body.String())
			}
		}
		start := now.AddDate(0, 0, 7).Format(time.DateOnly)
		apply := now.AddDate(0, 0, 5).Format(time.DateOnly)
		body := fmt.Sprintf(`{"title":"Design internship","description":"Write a report","details":{
			"category":"Design","skills":["Drawing"],"work_mode":"onsite","apply_deadline":%q,"internship":{
				"age_range":"all_eligible","learning_outcomes":"Practice design","start_date":%q,"duration_months":2,
				"hours_per_week":12,"capacity":3,"payment_mode":"end","total_stipend_toman":12000000,"delivery_mode":"staged",
				"onsite":{"supervisor_name":"Supervisor","supervisor_work_phone":"02112345678","address":"Office",
					"attendance_days":["saturday"],"attendance_hours":"09:00–13:00","training_plan":"Design exercises"},
				"stages":[{"id":"draft","title":"Draft","expected_output":"Initial design","acceptance_criteria":"Show a design", "deadline":%q},
					{"id":"final","title":"Final","expected_output":"Final report","acceptance_criteria":"Include results","deadline":%q}]
			}}}`, apply, start, start, now.AddDate(0, 0, 10).Format(time.DateOnly))
		const path = "/employer/internship-postings"
		var preview usecase.InternshipPostingPreview
		call(http.MethodPost, path+"/preview", body, "", http.StatusOK, &preview)
		if preview.Publication.CanPay || preview.Publication.ShortfallToman != 150000 || preview.Details.Internship.Stages[0].PaymentPercent != 50 ||
			!preview.Details.RequiresParentApproval {
			t.Fatalf("unexpected review: %+v", preview)
		}
		call(http.MethodPost, path, body, "internship-1", http.StatusPaymentRequired, nil)
		seedFinanceEmployerBalance(t, tx, employer.ID, entities.JobPostingPublicationFeeToman)
		call(http.MethodPost, path, body, "", http.StatusBadRequest, nil)
		var first, second entities.JobPostingPublication
		call(http.MethodPost, path, body, "internship-1", http.StatusCreated, &first)
		call(http.MethodPost, path, body, "internship-1", http.StatusCreated, &second)
		if first.ID == 0 || first.ID != second.ID || first.BalanceAfterToman != 0 {
			t.Fatalf("publication charged or duplicated on retry: %+v, %+v", first, second)
		}
		var public entities.PublishedOpportunity
		call(http.MethodGet, fmt.Sprintf("/opportunities/%d", first.ID), "", "", http.StatusOK, &public)
		if public.Capacity == nil || *public.Capacity != 3 || !public.AcceptingApplications ||
			public.Details.Internship.Onsite.SupervisorName != "Supervisor" || public.AmountToman != 12000000 {
			t.Fatalf("public posting does not match preview: %+v", public)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
