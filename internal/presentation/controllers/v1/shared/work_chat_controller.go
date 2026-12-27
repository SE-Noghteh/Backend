package shared

import (
	"context"
	"errors"
	"math"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/middleware"
)

const (
	workChatIOTimeout    = 5 * time.Second
	workChatPollInterval = time.Second
	workChatPingInterval = 25 * time.Second
	workChatReadTimeout  = 60 * time.Second
)

type workChatFrame struct {
	Type     string `json:"type"`
	Token    string `json:"token"`
	AfterID  uint64 `json:"after_id"`
	ClientID string `json:"client_id"`
	Text     string `json:"text"`
}

type workChatEvent struct {
	Type     string                    `json:"type"`
	Code     string                    `json:"code,omitempty"`
	ClientID string                    `json:"client_id,omitempty"`
	ID       uint64                    `json:"id,omitempty"`
	Message  *entities.WorkChatMessage `json:"message,omitempty"`
}

// @Summary Read employer work chat history
// @Tags Employer work agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param before_id query int false "Fetch messages older than this message ID"
// @Param limit query int false "Page size" minimum(1) maximum(100) default(50)
// @Success 200 {object} entities.WorkChatPage
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /employer/work-agreements/{id}/chat/messages [get]
func (c *WorkAgreementController) EmployerWorkChatHistory(ctx *gin.Context) {
	c.workChatHistory(ctx)
}

// @Summary Read job seeker work chat history
// @Tags Job seeker work agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param before_id query int false "Fetch messages older than this message ID"
// @Param limit query int false "Page size" minimum(1) maximum(100) default(50)
// @Success 200 {object} entities.WorkChatPage
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /job-seekers/work-agreements/{id}/chat/messages [get]
func (c *WorkAgreementController) SeekerWorkChatHistory(ctx *gin.Context) {
	c.workChatHistory(ctx)
}

func (c *WorkAgreementController) workChatHistory(ctx *gin.Context) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	var query struct {
		BeforeID uint64 `form:"before_id" binding:"max=9223372036854775807"`
		Limit    int    `form:"limit,default=50" binding:"min=1,max=100"`
	}
	if err := controllers.ReceiveQuery(ctx, &query); err != nil {
		controllers.RespondError(ctx, domainerrors.ErrInvalidJobApplication)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	request := ctx.Request.Context()
	actor, err := c.service.WorkChatActor(request, token, workAgreementRole(ctx))
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	page, err := c.service.WorkChatMessages(request, actor, id, entities.WorkChatQuery{BeforeID: query.BeforeID, Limit: query.Limit})
	respondJobApplication(ctx, http.StatusOK, page, err)
}

// @Summary Connect to employer work chat using WebSocket
// @Description After upgrading, send an auth frame with the employer access token and optional after_id. The connection is available from applicant selection through the end of the collaboration.
// @Tags Employer work agreements
// @Param id path int true "Contract ID" minimum(1)
// @Success 101 "Switching Protocols"
// @Failure 400,403 {object} controllers.ErrorResponse
// @Router /employer/work-agreements/{id}/chat/ws [get]
func (c *WorkAgreementController) EmployerWorkChatSocket(ctx *gin.Context) {
	c.workChatSocket(ctx)
}

// @Summary Connect to job seeker work chat using WebSocket
// @Description After upgrading, send an auth frame with the job seeker access token and optional after_id. The connection is available immediately after selection.
// @Tags Job seeker work agreements
// @Param id path int true "Contract ID" minimum(1)
// @Success 101 "Switching Protocols"
// @Failure 400,403 {object} controllers.ErrorResponse
// @Router /job-seekers/work-agreements/{id}/chat/ws [get]
func (c *WorkAgreementController) SeekerWorkChatSocket(ctx *gin.Context) {
	c.workChatSocket(ctx)
}

func (c *WorkAgreementController) workChatSocket(ctx *gin.Context) {
	id, err := controllers.ReceiveUintParam(ctx, "id", 63)
	if err != nil || id == 0 {
		controllers.RespondError(ctx, domainerrors.ErrInvalidJobApplication)
		return
	}
	upgrader := websocket.Upgrader{
		HandshakeTimeout: workChatIOTimeout,
		CheckOrigin:      middleware.NewCORSMiddleware().AllowsWebSocketOrigin,
	}
	conn, err := upgrader.Upgrade(ctx.Writer, ctx.Request, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	c.runWorkChat(ctx.Request.Context(), conn, workAgreementRole(ctx), id)
}

func writeWorkChat(conn *websocket.Conn, event workChatEvent) error {
	if err := conn.SetWriteDeadline(time.Now().Add(workChatIOTimeout)); err != nil {
		return err
	}
	return conn.WriteJSON(event)
}

func closeWorkChat(conn *websocket.Conn, code string) {
	_ = writeWorkChat(conn, workChatEvent{Type: "error", Code: code})
	status := websocket.ClosePolicyViolation
	switch code {
	case "chat_closed":
		status = websocket.CloseNormalClosure
	case "unavailable":
		status = websocket.CloseInternalServerErr
	}
	_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(status, code), time.Now().Add(workChatIOTimeout))
}

func workChatError(err error) string {
	switch {
	case errors.Is(err, domainerrors.ErrUnauthenticated):
		return "unauthorized"
	case errors.Is(err, domainerrors.ErrAgreementNotFound):
		return "not_found"
	case errors.Is(err, domainerrors.ErrWorkChatClosed):
		return "chat_closed"
	case errors.Is(err, domainerrors.ErrWorkChatMessageConflict):
		return "client_id_conflict"
	case errors.Is(err, domainerrors.ErrInvalidJobApplication):
		return "invalid_message"
	default:
		return "unavailable"
	}
}

func (c *WorkAgreementController) runWorkChat(ctx context.Context, conn *websocket.Conn, role enums.AccountRole, id uint64) {
	conn.SetReadLimit(32 * 1024)
	_ = conn.SetReadDeadline(time.Now().Add(workChatIOTimeout))
	var auth workChatFrame
	if err := conn.ReadJSON(&auth); err != nil || auth.Type != "auth" || auth.Token == "" || auth.AfterID > math.MaxInt64 {
		closeWorkChat(conn, "invalid_auth")
		return
	}
	authContext, cancelAuth := context.WithTimeout(ctx, workChatIOTimeout)
	actor, err := c.service.WorkChatActor(authContext, auth.Token, role)
	cancelAuth()
	if err != nil {
		closeWorkChat(conn, workChatError(err))
		return
	}

	afterID := auth.AfterID
	fetch := func() (*entities.WorkChatPage, error) {
		request, cancel := context.WithTimeout(ctx, workChatIOTimeout)
		defer cancel()
		return c.service.WorkChatMessages(request, actor, id, entities.WorkChatQuery{AfterID: &afterID, Limit: 100})
	}
	stream := func(page *entities.WorkChatPage) error {
		for i := range page.Messages {
			message := &page.Messages[i]
			if err := writeWorkChat(conn, workChatEvent{Type: "message", Message: message}); err != nil {
				return err
			}
			afterID = message.ID
		}
		return nil
	}
	page, err := fetch()
	if err != nil {
		closeWorkChat(conn, workChatError(err))
		return
	}
	if writeWorkChat(conn, workChatEvent{Type: "ready"}) != nil || stream(page) != nil {
		return
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	_ = conn.SetReadDeadline(time.Now().Add(workChatReadTimeout))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(workChatReadTimeout))
	})
	incoming := make(chan workChatFrame)
	go readWorkChat(ctx, conn, incoming)
	poll := time.NewTicker(workChatPollInterval)
	defer poll.Stop()
	heartbeat := time.NewTicker(workChatPingInterval)
	defer heartbeat.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			request, cancel := context.WithTimeout(ctx, workChatIOTimeout)
			current, err := c.service.WorkChatActor(request, auth.Token, role)
			cancel()
			if err != nil || current != actor {
				closeWorkChat(conn, "unauthorized")
				return
			}
			if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(workChatIOTimeout)); err != nil {
				return
			}
		case <-poll.C:
			page, err := fetch()
			if err != nil {
				closeWorkChat(conn, workChatError(err))
				return
			}
			if stream(page) != nil {
				return
			}
		case frame, open := <-incoming:
			if !open || !c.handleWorkChatFrame(ctx, conn, auth.Token, role, actor, id, frame) {
				return
			}
		}
	}
}

func readWorkChat(ctx context.Context, conn *websocket.Conn, incoming chan<- workChatFrame) {
	defer close(incoming)
	for {
		var frame workChatFrame
		if err := conn.ReadJSON(&frame); err != nil {
			return
		}
		select {
		case incoming <- frame:
		case <-ctx.Done():
			return
		}
	}
}

func (c *WorkAgreementController) handleWorkChatFrame(ctx context.Context, conn *websocket.Conn, token string, role enums.AccountRole, actor entities.AgreementActor, id uint64, frame workChatFrame) bool {
	if frame.Type != "send" {
		return writeWorkChat(conn, workChatEvent{Type: "error", Code: "invalid_message"}) == nil
	}
	request, cancel := context.WithTimeout(ctx, workChatIOTimeout)
	defer cancel()
	current, err := c.service.WorkChatActor(request, token, role)
	if err != nil || current != actor {
		closeWorkChat(conn, "unauthorized")
		return false
	}
	message, err := c.service.SendWorkChatMessage(request, actor, id, frame.ClientID, frame.Text)
	if err != nil {
		code := workChatError(err)
		if code == "chat_closed" || code == "not_found" {
			closeWorkChat(conn, code)
			return false
		}
		return writeWorkChat(conn, workChatEvent{Type: "error", Code: code}) == nil
	}
	return writeWorkChat(conn, workChatEvent{Type: "sent", ClientID: message.ClientID, ID: message.ID}) == nil
}
