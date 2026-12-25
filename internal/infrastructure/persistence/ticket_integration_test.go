package persistence_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"zedlancer/backend/internal/domain/entities"
)

func checkTicketFlow(t *testing.T, router http.Handler, call agreementTestCall, postingID, completedID uint64, owner, other, employer, parent, admin string) {
	t.Helper()
	const tickets = "/v1/tickets"
	const adminTickets = "/v1/admin/tickets"
	call("GET", tickets+"/categories", "", parent, http.StatusUnauthorized, nil)
	var categories struct {
		Categories []entities.TicketCategoryOption
	}
	call("GET", tickets+"/categories", "", owner, http.StatusOK, &categories)
	for _, category := range categories.Categories {
		requires := category.Code == entities.TicketCollaboration || category.Code == entities.TicketInternship
		if category.RequiresReference != requires {
			t.Fatalf("unexpected ticket category: %+v", category)
		}
	}
	var options entities.TicketOptionsPage
	call("GET", tickets+"/options/collaboration", "", owner, http.StatusOK, &options)
	if !slices.ContainsFunc(options.Options, func(o entities.TicketReferenceOption) bool {
		return o.Kind == entities.TicketAgreement && o.ID == completedID && o.Status == "completed"
	}) || slices.ContainsFunc(options.Options, func(o entities.TicketReferenceOption) bool { return o.Kind == entities.TicketPosting }) {
		t.Fatalf("wrong job-seeker ticket choices: %+v", options)
	}
	call("GET", tickets+"/options/collaboration", "", employer, http.StatusOK, &options)
	if !slices.ContainsFunc(options.Options, func(o entities.TicketReferenceOption) bool {
		return o.Kind == entities.TicketPosting && o.ID == postingID
	}) {
		t.Fatalf("missing owned posting: %+v", options)
	}
	call("GET", tickets+"/options/internship", "", other, http.StatusOK, &options)
	if !slices.ContainsFunc(options.Options, func(o entities.TicketReferenceOption) bool { return o.Kind == entities.TicketAgreement }) {
		t.Fatalf("missing internship: %+v", options)
	}
	call("GET", tickets+"/options/wallet", "", owner, http.StatusBadRequest, nil)
	linked := fmt.Sprintf(`{"category":"collaboration","reference_kind":"agreement","reference_id":%d,"message":"Need help"}`, completedID)
	call("POST", tickets, linked, other, http.StatusBadRequest, nil)
	call("POST", tickets, `{"category":"internship","message":"Missing reference"}`, other, http.StatusBadRequest, nil)
	call("POST", tickets, fmt.Sprintf(`{"category":"account","reference_kind":"posting","reference_id":%d,"message":"Unexpected reference"}`, postingID), employer, http.StatusBadRequest, nil)
	call("POST", tickets, fmt.Sprintf(`{"category":"collaboration","reference_kind":"posting","reference_id":%d,"message":"Posting question"}`, postingID), employer, http.StatusCreated, nil)
	var ticket entities.TicketThread

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for k, v := range map[string]string{"category": "collaboration", "reference_kind": "agreement", "reference_id": fmt.Sprint(completedID), "message": "My first message"} {
		if err := writer.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	file, err := writer.CreateFormFile("attachments", "support.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("%PDF-1.5\n")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, tickets, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", owner)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)
	if resp.Code != http.StatusCreated || json.Unmarshal(resp.Body.Bytes(), &ticket) != nil ||
		ticket.Ticket.Reference == nil || ticket.Ticket.Reference.ID != completedID ||
		ticket.Ticket.Status != entities.TicketOpen || len(ticket.Messages) != 1 || len(ticket.Messages[0].Attachments) != 1 {
		t.Fatalf("ticket creation: %d %s", resp.Code, resp.Body)
	}

	path := fmt.Sprintf("%s/%d", tickets, ticket.Ticket.ID)
	attachment := fmt.Sprintf("%s/messages/%d/attachments/1", path, ticket.Messages[0].ID)
	call("GET", path, "", other, http.StatusNotFound, nil)
	call("GET", path, "", employer, http.StatusNotFound, nil)
	call("GET", attachment, "", other, http.StatusNotFound, nil)
	call("POST", path+"/messages", `{"message":"Unauthorized reply"}`, other, http.StatusNotFound, nil)
	var download struct{ URL string }
	call("GET", attachment, "", owner, http.StatusOK, &download)
	if download.URL == "" || strings.Contains(resp.Body.String(), "tickets/") {
		t.Fatal("ticket file metadata should be private")
	}
	call("GET", attachment, "", admin, http.StatusOK, nil)
	call("POST", path+"/messages", `{"message":"My second message before support replies"}`, owner, http.StatusCreated, nil)
	call("POST", path+"/messages", `{"message":"Support reply"}`, admin, http.StatusCreated, nil)
	call("GET", path+"?limit=2", "", owner, http.StatusOK, &ticket)
	if ticket.Ticket.Status != entities.TicketAnswered || len(ticket.Messages) != 2 || ticket.Messages[0].Sender != "user" ||
		ticket.Messages[1].Sender != "admin" || ticket.NextBeforeID == 0 {
		t.Fatalf("wrong ticket history: %+v", ticket)
	}
	var older entities.TicketThread
	call("GET", fmt.Sprintf("%s?before_id=%d", path, ticket.NextBeforeID), "", admin, http.StatusOK, &older)
	if len(older.Messages) != 1 || older.Messages[0].Text != "My first message" {
		t.Fatalf("missing older messages: %+v", older)
	}
	var list entities.TicketPage
	call("GET", adminTickets+"?status=answered", "", owner, http.StatusUnauthorized, nil)
	call("GET", adminTickets+"?status=answered", "", admin, http.StatusOK, &list)
	if !slices.ContainsFunc(list.Tickets, func(item entities.Ticket) bool { return item.ID == ticket.Ticket.ID }) {
		t.Fatalf("admin list missing answered ticket: %+v", list)
	}
	call("GET", tickets, "", other, http.StatusOK, &list)
	if len(list.Tickets) != 0 {
		t.Fatalf("owner list exposes another account's tickets: %+v", list)
	}
	statusPath := fmt.Sprintf("%s/%d/status", adminTickets, ticket.Ticket.ID)
	call("PUT", statusPath, `{"status":"closed"}`, owner, http.StatusUnauthorized, nil)
	call("POST", path+"/messages", `{"message":"My follow-up"}`, owner, http.StatusCreated, nil)
	call("GET", path, "", admin, http.StatusOK, &ticket)
	if ticket.Ticket.Status != entities.TicketOpen {
		t.Fatalf("owner follow-up did not move ticket to open: %+v", ticket)
	}
	call("PUT", statusPath, `{"status":"closed"}`, admin, http.StatusOK, nil)
	call("POST", path+"/messages", `{"message":"While closed"}`, owner, http.StatusConflict, nil)
	call("PUT", statusPath, `{"status":"open"}`, admin, http.StatusOK, nil)
	call("POST", path+"/messages", `{"message":"After reopening"}`, owner, http.StatusCreated, nil)
}
