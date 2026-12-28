package persistence_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/ports"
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
	const callbackPath = "/v1/payments/callback/gateway"
	checkoutCalls := gateway.created
	call := func(purpose, body, key string, status int, out any) {
		t.Helper()
		financeRequest(t, router, http.MethodPost, path, body, purpose, key, status, out)
	}
	financeRequest(t, router, http.MethodPost, "/v1/employer/wallet/top-up", "", employer, "", http.StatusNotFound, nil)
	financeRequest(t, router, http.MethodGet, "/v1/employer/finance/summary", "", seeker, "", http.StatusUnauthorized, nil)
	financeRequest(t, router, http.MethodGet, "/v1/job-seekers/finance/summary", "", employer, "", http.StatusUnauthorized, nil)
	var mismatch, failed, attempt, replay entities.FinanceTopUp
	const walletAmount = `{"purpose":"wallet","amount_toman":100}`
	call(employer, walletAmount, "finance-mismatch", http.StatusOK, &mismatch)
	callback := func(attempt entities.FinanceTopUp, verified ports.VerifiedWorkPayment, expected string) {
		t.Helper()
		gateway.result = verified
		var result struct{ Status string }
		financeRequest(t, router, http.MethodPost, callbackPath, fmt.Sprintf(`{"payment_id":%q}`, attempt.ID), "", "", http.StatusOK, &result)
		if result.Status != expected {
			t.Fatalf("callback status: %q, want %q", result.Status, expected)
		}
	}
	callback(mismatch, ports.VerifiedWorkPayment{Status: "paid", AmountToman: 99, Reference: "finance-wrong-amount", PaidAt: time.Now().Add(-time.Second)}, "requires_reconciliation")
	call(employer, walletAmount, "finance-failed", http.StatusOK, &failed)
	callback(failed, ports.VerifiedWorkPayment{Status: "failed"}, "failed")
	body := fmt.Sprintf(`{"purpose":"contract","contract_id":%d}`, contractID)
	call(employer, body, "finance-contract", http.StatusOK, &attempt)
	call(employer, body, "finance-contract", http.StatusOK, &replay)
	call(employer, walletAmount, "finance-contract", http.StatusConflict, nil)
	if attempt.ID == "" || replay.ID != attempt.ID || attempt.AmountToman != total || attempt.PaymentURL == "" || gateway.created != checkoutCalls+3 {
		t.Fatalf("checkout was not idempotent: %+v %+v", attempt, replay)
	}
	callback(attempt, ports.VerifiedWorkPayment{Status: "paid", AmountToman: total, Reference: "finance-contract-reference", PaidAt: time.Now().Add(-time.Second)}, "paid")
	callback(attempt, gateway.result, "paid")
	var funding entities.FinanceFunding
	financeRequest(t, router, http.MethodPost, fundPath, "", employer, "", http.StatusOK, &funding)
	if funding.Status != "funded" || funding.WalletBalanceToman != 0 || funding.ShortfallToman != 0 {
		t.Fatalf("top-up and escrow mismatch: %+v", funding)
	}
	var summary entities.EmployerFinanceSummary
	financeRequest(t, router, http.MethodGet, "/v1/employer/finance/summary", "", employer, "", http.StatusOK, &summary)
	if summary.AvailableToman != 0 || summary.HeldToman != total || summary.PendingTopUpToman != 100 {
		t.Fatalf("unexpected employer summary: %+v", summary)
	}
	var history entities.FinanceTransactionPage
	financeRequest(t, router, http.MethodGet, "/v1/employer/finance/transactions?type=wallet&limit=2", "", employer, "", http.StatusOK, &history)
	if len(history.Items) != 2 || !history.HasMore || history.Items[0].Type != "top_up" {
		t.Fatalf("unexpected employer history: %+v", history)
	}
	var detail entities.FinanceTransaction
	financeRequest(t, router, http.MethodGet, "/v1/employer/finance/transactions/"+attempt.ID, "", employer, "", http.StatusOK, &detail)
	if len(detail.Timeline) != 2 || detail.Status != "paid" || detail.BalanceAfterToman == nil || *detail.BalanceAfterToman != total {
		t.Fatalf("top-up ledger mismatch: %+v", detail)
	}
	print := financeRequest(t, router, http.MethodGet, fmt.Sprintf("/v1/employer/finance/invoices/escrow:%d/print", contractID), "", employer, "", http.StatusOK, nil)
	if !strings.Contains(print, "<!doctype html>") {
		t.Fatal("expected a printable invoice")
	}
	var queue []entities.FinanceAdminTopUp
	financeRequest(t, router, http.MethodGet, "/v1/admin/finance/top-ups?status=requires_reconciliation", "", admin, "", http.StatusOK, &queue)
	if len(queue) != 1 || queue[0].ID != mismatch.ID || queue[0].VerifiedAmountToman == nil || *queue[0].VerifiedAmountToman != 99 {
		t.Fatalf("mismatched gateway amount missing from reconciliation: %+v", queue)
	}
	refundPath := "/v1/admin/finance/top-ups/" + mismatch.ID + "/reconciliation"
	const refund = `{"action":"refunded","reference":"finance-external-refund","reason":"Gateway returned the mismatched charge"}`
	financeRequest(t, router, http.MethodPut, refundPath, refund, admin, "", http.StatusOK, nil)
	financeRequest(t, router, http.MethodPut, refundPath, refund, admin, "", http.StatusOK, nil)
	financeRequest(t, router, http.MethodGet, "/v1/employer/finance/summary", "", employer, "", http.StatusOK, &summary)
	if summary.AvailableToman != 0 || summary.PendingTopUpToman != 0 {
		t.Fatalf("external refund affected the wallet balance: %+v", summary)
	}
	var audit []entities.FinanceAuditEvent
	financeRequest(t, router, http.MethodGet, "/v1/admin/finance/ledger?side=employer&status=refunded", "", admin, "", http.StatusOK, &audit)
	if len(audit) != 1 || audit[0].TransactionID != mismatch.ID || audit[0].RecordedBy == "" {
		t.Fatalf("missing reconciliation record: %+v", audit)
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
	request(seeker, "unverified", 1, http.StatusForbidden, nil)
	request(other, "another-owner", 1, http.StatusNotFound, nil)
	financeRequest(t, router, http.MethodPut, fmt.Sprintf("%s/destinations/%d/review", adminPath, dest.ID),
		`{"status":"verified","reason":"Verified against bank records","verification_reference":"verified-finance-destination"}`, admin, "", http.StatusOK, nil)
	request(seeker, "over-balance", total+1, http.StatusPaymentRequired, nil)
	var first, replay entities.FinanceWithdrawal
	request(seeker, "withdraw", total, http.StatusOK, &first)
	request(seeker, "withdraw", total, http.StatusOK, &replay)
	request(seeker, "withdraw", total-1, http.StatusConflict, nil)
	if first.ID == 0 || first.ID != replay.ID || first.Status != "requested" {
		t.Fatalf("withdrawal was not idempotent: %+v %+v", first, replay)
	}
	var summary entities.SeekerFinanceSummary
	financeRequest(t, router, http.MethodGet, path+"/summary", "", seeker, "", http.StatusOK, &summary)
	if summary.AvailableToWithdrawToman != 0 || summary.PendingWithdrawalToman != total || summary.EarnedTotalToman != total {
		t.Fatalf("withdrawal was not reserved: %+v", summary)
	}
	financeRequest(t, router, http.MethodDelete, fmt.Sprintf("%s/destinations/%d", path, dest.ID), "", seeker, "", http.StatusConflict, nil)
	decision := fmt.Sprintf("%s/withdrawals/%d/decision", adminPath, first.ID)
	financeRequest(t, router, http.MethodPut, decision, `{"status":"processing"}`, admin, "", http.StatusOK, nil)
	const failure = `{"status":"failed","reason":"Bank rejected transfer"}`
	financeRequest(t, router, http.MethodPut, decision, failure, admin, "", http.StatusOK, nil)
	financeRequest(t, router, http.MethodPut, decision, failure, admin, "", http.StatusOK, nil)
	financeRequest(t, router, http.MethodGet, path+"/summary", "", seeker, "", http.StatusOK, &summary)
	if summary.AvailableToWithdrawToman != total || summary.PendingWithdrawalToman != 0 {
		t.Fatalf("failed withdrawal was not reversed exactly once: %+v", summary)
	}
	var detail entities.FinanceTransaction
	financeRequest(t, router, http.MethodGet, fmt.Sprintf("%s/transactions/withdrawal:%d", path, first.ID), "", seeker, "", http.StatusOK, &detail)
	if len(detail.Timeline) != 3 || detail.FailureReason == "" || detail.Status != "failed" {
		t.Fatalf("missing withdrawal audit trail: %+v", detail)
	}
	financeRequest(t, router, http.MethodGet, fmt.Sprintf("%s/transactions/withdrawal:%d", path, first.ID), "", other, "", http.StatusNotFound, nil)
	var next entities.FinanceWithdrawal
	request(seeker, "paid-withdrawal", 1, http.StatusOK, &next)
	paidPath := fmt.Sprintf("%s/withdrawals/%d/decision", adminPath, next.ID)
	financeRequest(t, router, http.MethodPut, paidPath, `{"status":"processing"}`, admin, "", http.StatusOK, nil)
	financeRequest(t, router, http.MethodPut, paidPath, `{"status":"paid","reference":"finance-bank-paid"}`, admin, "", http.StatusOK, nil)
	financeRequest(t, router, http.MethodGet, path+"/summary", "", seeker, "", http.StatusOK, &summary)
	if summary.WithdrawnTotalToman != 1 || summary.AvailableToWithdrawToman != total-1 {
		t.Fatalf("bank payment did not use the reserved funds: %+v", summary)
	}
	const reversal = `{"status":"reversed","reference":"finance-bank-return","reason":"Bank returned the payment"}`
	financeRequest(t, router, http.MethodPut, paidPath, reversal, admin, "", http.StatusOK, nil)
	financeRequest(t, router, http.MethodPut, paidPath, reversal, admin, "", http.StatusOK, nil)
	financeRequest(t, router, http.MethodGet, path+"/summary", "", seeker, "", http.StatusOK, &summary)
	if summary.WithdrawnTotalToman != 0 || summary.AvailableToWithdrawToman != total {
		t.Fatalf("reversed payout did not restore balance exactly once: %+v", summary)
	}

}
