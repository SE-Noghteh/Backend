package persistence_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
)

// The integration fixture uses a single PostgreSQL transaction, which cannot
// run parallel queries. Serialize its calls while exercising both live sockets.
type workChatFixtureService struct {
	usecase.WorkAgreementService
	mu sync.Mutex
}

func (s *workChatFixtureService) WorkChatActor(ctx context.Context, token string, role enums.AccountRole) (entities.AgreementActor, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.WorkAgreementService.WorkChatActor(ctx, token, role)
}

func (s *workChatFixtureService) WorkChatMessages(ctx context.Context, actor entities.AgreementActor, id uint64, query entities.WorkChatQuery) (*entities.WorkChatPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.WorkAgreementService.WorkChatMessages(ctx, actor, id, query)
}

func (s *workChatFixtureService) SendWorkChatMessage(ctx context.Context, actor entities.AgreementActor, id uint64, clientID, text string) (*entities.WorkChatMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.WorkAgreementService.SendWorkChatMessage(ctx, actor, id, clientID, text)
}

type chatTestEvent struct {
	Type    string                   `json:"type"`
	Code    string                   `json:"code"`
	ID      uint64                   `json:"id"`
	Message entities.WorkChatMessage `json:"message"`
}

func checkWorkChatAfterSelection(t *testing.T, router http.Handler, call agreementTestCall, path func(string) string, employer, seeker, other, parent string) func(func()) {
	t.Helper()
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	connect := func(url, auth string, afterID uint64) *websocket.Conn {
		t.Helper()
		address := "ws" + strings.TrimPrefix(server.URL, "http") + url + "/chat/ws"
		conn, response, err := websocket.DefaultDialer.Dial(address, nil)
		if err != nil {
			t.Fatalf("chat upgrade: %v, response %v", err, response)
		}
		t.Cleanup(func() { _ = conn.Close() })
		if err := conn.WriteJSON(map[string]any{"type": "auth", "token": strings.TrimPrefix(auth, "Bearer "), "after_id": afterID}); err != nil {
			t.Fatal(err)
		}
		return conn
	}
	expect := func(conn *websocket.Conn, kind string) chatTestEvent {
		t.Helper()
		if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
		for {
			var event chatTestEvent
			if err := conn.ReadJSON(&event); err != nil {
				t.Fatalf("waiting for chat %s: %v", kind, err)
			}
			if event.Type == kind {
				return event
			}
			if event.Type != "message" {
				t.Fatalf("expected chat %s, got %+v", kind, event)
			}
		}
	}
	send := func(conn *websocket.Conn, clientID, text string) uint64 {
		t.Helper()
		if err := conn.WriteJSON(map[string]string{"type": "send", "client_id": clientID, "text": text}); err != nil {
			t.Fatal(err)
		}
		return expect(conn, "sent").ID
	}

	unauthorized := connect(path(seeker), parent, 0)
	if event := expect(unauthorized, "error"); event.Code != "unauthorized" {
		t.Fatalf("parent was allowed to join work chat: %+v", event)
	}
	_ = unauthorized.Close()
	unrelated := connect(path(seeker), other, 0)
	if event := expect(unrelated, "error"); event.Code != "not_found" {
		t.Fatalf("unrelated job seeker was allowed to join work chat: %+v", event)
	}
	_ = unrelated.Close()
	call(http.MethodGet, path(seeker)+"/chat/messages", "", other, http.StatusNotFound, nil)

	employerSocket := connect(path(employer), employer, 0)
	expect(employerSocket, "ready")
	seekerSocket := connect(path(seeker), seeker, 0)
	expect(seekerSocket, "ready")

	firstID := send(employerSocket, "employer-1", "Can we discuss the scope?")
	if event := expect(seekerSocket, "message"); event.Message.ID != firstID ||
		event.Message.Sender != "employer" || event.Message.Text != "Can we discuss the scope?" {
		t.Fatalf("job seeker did not receive the employer message: %+v", event)
	}
	if retried := send(employerSocket, "employer-1", "Can we discuss the scope?"); retried != firstID {
		t.Fatalf("chat retry inserted a duplicate: %d != %d", retried, firstID)
	}
	secondID := send(seekerSocket, "seeker-1", "Yes, I have a question.")
	message := expect(employerSocket, "message").Message
	if message.ID == firstID {
		message = expect(employerSocket, "message").Message
	}
	if message.ID != secondID || message.Sender != "job_seeker" {
		t.Fatalf("employer did not receive the job seeker message: %+v", message)
	}
	_ = employerSocket.Close()
	_ = seekerSocket.Close()

	reconnect := connect(path(seeker), seeker, firstID)
	expect(reconnect, "ready")
	if event := expect(reconnect, "message"); event.Message.ID != secondID {
		t.Fatalf("chat reconnection did not resume after the cursor: %+v", event)
	}
	_ = reconnect.Close()

	var page entities.WorkChatPage
	call(http.MethodGet, path(seeker)+"/chat/messages?limit=1", "", seeker, http.StatusOK, &page)
	if len(page.Messages) != 1 || page.Messages[0].ID != secondID || page.NextBeforeID != secondID || !page.CanSend {
		t.Fatalf("unexpected chat history page: %+v", page)
	}
	call(http.MethodGet, fmt.Sprintf("%s/chat/messages?before_id=%d", path(seeker), page.NextBeforeID), "", seeker, http.StatusOK, &page)
	if len(page.Messages) != 1 || page.Messages[0].ID != firstID {
		t.Fatalf("unexpected previous chat page: %+v", page)
	}

	return func(finish func()) {
		t.Helper()
		activeSocket := connect(path(seeker), seeker, secondID)
		expect(activeSocket, "ready")
		finish()
		if event := expect(activeSocket, "error"); event.Code != "chat_closed" {
			t.Fatalf("open socket was not closed at completion: %+v", event)
		}
		_ = activeSocket.Close()
		closed := connect(path(employer), employer, secondID)
		if event := expect(closed, "error"); event.Code != "chat_closed" {
			t.Fatalf("a completed agreement allowed a chat connection: %+v", event)
		}
		_ = closed.Close()
		call(http.MethodGet, path(seeker)+"/chat/messages", "", seeker, http.StatusOK, &page)
		if page.CanSend || len(page.Messages) != 2 || page.Messages[0].ID != firstID || page.Messages[1].ID != secondID {
			t.Fatalf("expected read-only history after completion: %+v", page)
		}
		var detail shared.WorkAgreementResponse
		call(http.MethodGet, path(seeker), "", seeker, http.StatusOK, &detail)
		if detail.Chat == nil || detail.Chat.HistoryPath == "" || detail.Chat.WebSocketPath != "" {
			t.Fatalf("completed work advertises live chat: %+v", detail.Chat)
		}
	}
}
