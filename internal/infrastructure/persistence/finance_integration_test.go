package persistence_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func seedFinanceEmployerBalance(t *testing.T, tx *gorm.DB, employerID uint64, balance int64) {
	t.Helper()
	row := models.EmployerWalletModel{EmployerID: employerID, BalanceToman: balance}
	if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "employer_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"balance_toman"})}).Create(&row).Error; err != nil {
		t.Fatal(err)
	}
}

func financeRequest(t *testing.T, router http.Handler, method, path, body, auth, key string, want int, out any) string {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	if response.Code != want || (out != nil && json.Unmarshal(response.Body.Bytes(), out) != nil) {
		t.Fatalf("%s %s: got %d, want %d: %s", method, path, response.Code, want, response.Body)
	}
	return response.Body.String()
}

func checkFinanceTopUps(t *testing.T, router http.Handler, gateway *testWorkGateway, employer, seeker, admin, fundPath string, contractID uint64, total int64) {
	t.Helper()
	const path = "/v1/employer/finance/top-ups"
	checkoutCalls := gateway.created
	body := fmt.Sprintf(`{"amount_toman":%d}`, total)
	var attempt, replay entities.FinanceTopUp
	financeRequest(t, router, http.MethodPost, "/v1/employer/wallet/top-up", "", employer, "", http.StatusNotFound, nil)
	financeRequest(t, router, http.MethodPost, path, body, seeker, "", http.StatusUnauthorized, nil)
	financeRequest(t, router, http.MethodGet, "/v1/job-seekers/finance/summary", "", employer, "", http.StatusUnauthorized, nil)
	financeRequest(t, router, http.MethodPost, path, `{"amount_toman":0}`, employer, "", http.StatusBadRequest, nil)
	financeRequest(t, router, http.MethodPost, path, body, employer, "finance-contract", http.StatusOK, &attempt)
	financeRequest(t, router, http.MethodPost, path, body, employer, "finance-contract", http.StatusOK, &replay)
	financeRequest(t, router, http.MethodPost, path, `{"amount_toman":1}`, employer, "finance-contract", http.StatusConflict, nil)
	if attempt.ID == "" || replay.ID != attempt.ID || attempt.AmountToman != total || !attempt.Simulated ||
		attempt.Status != "completed" || attempt.BalanceAfterToman == nil || *attempt.BalanceAfterToman != total || gateway.created != checkoutCalls {
		t.Fatalf("unexpected simulated credit: %+v %+v", attempt, replay)
	}
	financeRequest(t, router, http.MethodPost, path+"/"+attempt.ID+"/verify", "", employer, "", http.StatusNotFound, nil)
	var funding entities.FinanceFunding
	financeRequest(t, router, http.MethodPost, fundPath, "", employer, "", http.StatusOK, &funding)
	if funding.Status != "funded" || funding.WalletBalanceToman != 0 || funding.ShortfallToman != 0 {
		t.Fatalf("top-up and escrow mismatch: %+v", funding)
	}
	var summary entities.EmployerFinanceSummary
	financeRequest(t, router, http.MethodGet, "/v1/employer/finance/summary", "", employer, "", http.StatusOK, &summary)
	if summary.AvailableToman != 0 || summary.HeldToman != total || summary.PendingTopUpToman != 0 {
		t.Fatalf("unexpected employer summary: %+v", summary)
	}
	var history entities.FinanceTransactionPage
	financeRequest(t, router, http.MethodGet, "/v1/employer/finance/transactions?type=wallet&limit=2", "", employer, "", http.StatusOK, &history)
	if len(history.Items) != 1 || history.HasMore || history.Items[0].Type != "top_up" {
		t.Fatalf("unexpected employer history: %+v", history)
	}
	var detail entities.FinanceTransaction
	financeRequest(t, router, http.MethodGet, "/v1/employer/finance/transactions/"+attempt.ID, "", employer, "", http.StatusOK, &detail)
	if len(detail.Timeline) != 1 || detail.Status != "completed" || detail.BalanceAfterToman == nil || *detail.BalanceAfterToman != total {
		t.Fatalf("top-up ledger mismatch: %+v", detail)
	}
	print := financeRequest(t, router, http.MethodGet, fmt.Sprintf("/v1/employer/finance/invoices/escrow:%d/print", contractID), "", employer, "", http.StatusOK, nil)
	if !strings.Contains(print, "<!doctype html>") {
		t.Fatal("expected a printable invoice")
	}
	var queue []entities.FinanceAdminTopUp
	financeRequest(t, router, http.MethodGet, "/v1/admin/finance/top-ups?status=completed", "", admin, "", http.StatusOK, &queue)
	if len(queue) != 1 || queue[0].ID != attempt.ID {
		t.Fatalf("simulated credit missing from admin list: %+v", queue)
	}
}

func checkFinanceWithdrawals(t *testing.T, tx *gorm.DB, router http.Handler, seeker, other, admin string, seekerID uint64, total int64) {
	t.Helper()
	if err := tx.Model(&models.JobSeekerModel{}).Where("id = ?", seekerID).Update("admin_approval_status", "approved").Error; err != nil {
		t.Fatal(err)
	}
	const path = "/v1/job-seekers/finance"
	const adminPath = "/v1/admin/finance"
	var dest entities.FinanceDestination
	const accountNumber = "6037990000001234"
	raw := financeRequest(t, router, http.MethodPost, path+"/destinations",
		fmt.Sprintf(`{"number":%q,"holder_name":"Work Seeker","bank_name":"Melli"}`, accountNumber),
		seeker, "", http.StatusCreated, &dest)
	if strings.Contains(raw, accountNumber) || dest.LastFour != "1234" || !dest.IsDefault || dest.VerificationStatus != "pending" {
		t.Fatalf("invalid masked destination: %s", raw)
	}
	request := func(token, key string, amount int64, expected int, output any) {
		t.Helper()
		financeRequest(t, router, http.MethodPost, path+"/withdrawals", fmt.Sprintf(`{"amount_toman":%d,"destination_id":%d}`, amount, dest.ID),
			token, key, expected, output)
	}
	request(other, "another-owner", 1, http.StatusNotFound, nil)
	request(seeker, "over-balance", total+1, http.StatusPaymentRequired, nil)
	var cancelled entities.FinanceWithdrawal
	financeRequest(t, router, http.MethodPost, path+"/withdrawals", `{"amount_toman":1}`, seeker, "without-destination", http.StatusOK, &cancelled)
	if cancelled.DestinationID != 0 || cancelled.Status != "processing" {
		t.Fatalf("unexpected amount-only withdrawal: %+v", cancelled)
	}
	cancelPath := fmt.Sprintf("%s/withdrawals/%d/cancel", path, cancelled.ID)
	financeRequest(t, router, http.MethodPost, cancelPath, "", seeker, "", http.StatusOK, nil)
	financeRequest(t, router, http.MethodPost, cancelPath, "", seeker, "", http.StatusOK, nil)
	var first, replay entities.FinanceWithdrawal
	request(seeker, "withdraw", total, http.StatusOK, &first)
	request(seeker, "withdraw", total, http.StatusOK, &replay)
	request(seeker, "withdraw", total-1, http.StatusConflict, nil)
	if first.ID == 0 || first.ID != replay.ID || first.Status != "processing" || !first.Simulated {
		t.Fatalf("withdrawal was not idempotent: %+v %+v", first, replay)
	}
	var summary entities.SeekerFinanceSummary
	financeRequest(t, router, http.MethodGet, path+"/summary", "", seeker, "", http.StatusOK, &summary)
	if summary.AvailableToWithdrawToman != 0 || summary.PendingWithdrawalToman != total || summary.EarnedTotalToman != total {
		t.Fatalf("withdrawal was not reserved: %+v", summary)
	}
	financeRequest(t, router, http.MethodDelete, fmt.Sprintf("%s/destinations/%d", path, dest.ID), "", seeker, "", http.StatusConflict, nil)
	decision := fmt.Sprintf("%s/withdrawals/%d/decision", adminPath, first.ID)
	var queue []entities.FinanceAdminWithdrawal
	financeRequest(t, router, http.MethodGet, adminPath+"/withdrawals?status=processing", "", admin, "", http.StatusOK, &queue)
	if len(queue) != 1 || queue[0].ID != first.ID {
		t.Fatalf("withdrawal missing from administrator queue: %+v", queue)
	}
	const done = `{"status":"completed"}`
	financeRequest(t, router, http.MethodPut, decision, done, seeker, "", http.StatusUnauthorized, nil)
	financeRequest(t, router, http.MethodPut, decision, done, admin, "", http.StatusOK, nil)
	financeRequest(t, router, http.MethodPut, decision, done, admin, "", http.StatusOK, nil)
	financeRequest(t, router, http.MethodGet, path+"/summary", "", seeker, "", http.StatusOK, &summary)
	if summary.AvailableToWithdrawToman != 0 || summary.PendingWithdrawalToman != 0 || summary.WithdrawnTotalToman != total {
		t.Fatalf("admin completion did not settle the reservation once: %+v", summary)
	}
	var detail entities.FinanceTransaction
	detailPath := fmt.Sprintf("%s/transactions/withdrawal:%d", path, first.ID)
	financeRequest(t, router, http.MethodGet, detailPath, "", seeker, "", http.StatusOK, &detail)
	if len(detail.Timeline) != 2 || detail.Timeline[0].Status != "processing" || detail.Status != "completed" {
		t.Fatalf("unexpected withdrawal timeline: %+v", detail)
	}
	financeRequest(t, router, http.MethodGet, detailPath, "", other, "", http.StatusNotFound, nil)
}
