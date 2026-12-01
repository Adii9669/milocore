package websockets

import (
	"chat-server/internals/services"
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
)

const (
	writeWait      = 10 * time.Second    // writeWait      → max time allowed for a write
	pongWait       = 60 * time.Second    // pongWait       → if no pong within 60s connection dies
	pingPeriod     = (pongWait * 9) / 10 // pingPeriod     → send ping every ~54s
	maxMessageSize = 8192                // maxMessageSize → max incoming message size (8KB)
)

type Client struct {
	conn *websocket.Conn
	send chan []byte

	userID   uuid.UUID
	channels map[uuid.UUID]bool

	hub *Hub

	ctx    context.Context
	cancel context.CancelFunc

	messageService  services.MessageService
	membership      ChannelMembership
	database        *gorm.DB
	messageLimiter  *rate.Limiter
	typingLimiter   *rate.Limiter
	readLimiter     *rate.Limiter
	presenceLimiter *rate.Limiter
	lastTyping      time.Time
}

func NewClient(
	conn *websocket.Conn,
	userID uuid.UUID,
	hub *Hub,
	ctx context.Context,
	cancel context.CancelFunc,
	messageService services.MessageService,
) *Client {
	return &Client{
		conn:            conn,
		send:            make(chan []byte, 256),
		userID:          userID,
		channels:        make(map[uuid.UUID]bool),
		hub:             hub,
		ctx:             ctx,
		cancel:          cancel,
		messageService:  messageService,
		messageLimiter:  rate.NewLimiter(rate.Every(200*time.Millisecond), 5),
		typingLimiter:   rate.NewLimiter(rate.Every(500*time.Millisecond), 2),
		readLimiter:     rate.NewLimiter(rate.Every(100*time.Millisecond), 10),
		presenceLimiter: rate.NewLimiter(rate.Every(1*time.Second), 2),
	}
}

// readPump
func (c *Client) readPump() {
	defer func() {
		// On exit, unregister client and close connection
		c.cancel()
		c.conn.Close()
		c.recordLastActive()
		c.hub.unregister <- c
	}()

	//this is to check the connection is still alive or not
	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	//endless loop for reading message from the client
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Println("ws closed:", err)
			}
			break
		}

		var wsMsg WSMessage
		if err := json.Unmarshal(data, &wsMsg); err != nil {
			continue
		}

		switch wsMsg.Type {
		case "get_presence":
			if c.presenceLimiter.Allow() {
				c.sendPresence(wsMsg.ReceiverID)
			}
		case "join_channel":
			if c.presenceLimiter.Allow() {
				c.changeSubscription(wsMsg.ChannelID, true)
			}
		case "leave_channel":
			c.changeSubscription(wsMsg.ChannelID, false)
		case "dm":
			if !c.messageLimiter.Allow() {
				log.Printf(
					"dm rate limit user=%s",
					c.userID,
				)
				continue
			}
			c.handleDmMessage(wsMsg)
		case "channel_message":
			if !c.messageLimiter.Allow() {
				log.Printf(
					"rate limit type=%s user=%s ip=%s",
					wsMsg.Type,
					c.userID,
					c.conn.RemoteAddr(),
				)
				continue
			}
			c.handleChannelMessage(wsMsg)
		case "typing_start":

			if !c.typingLimiter.Allow() {

				log.Printf(
					"rate limit type=%s user=%s ip=%s",
					wsMsg.Type,
					c.userID,
					c.conn.RemoteAddr(),
				)
				continue
			}
			if time.Since(c.lastTyping) < 2*time.Second {
				continue
			}

			c.lastTyping = time.Now()

			wsMsg.UserID = c.userID
			c.hub.roomAction <- func() { c.hub.broadcastTyping(c, wsMsg) }

		case "typing_stop":

			wsMsg.UserID = c.userID
			c.hub.roomAction <- func() { c.hub.broadcastTyping(c, wsMsg) }
		case "delivered", "read":
			if wsMsg.MessageID != nil && c.readLimiter.Allow() {
				c.handleReceipt(*wsMsg.MessageID, string(wsMsg.Type))
			}
		default:
			log.Printf(
				"unknown ws type=%s user=%s",
				wsMsg.Type,
				c.userID,
			)
		}

	}
}

// writePump
func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)

	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		//this case if for singnalling when the client disconnects from the server
		//and using context we can signal our go routine to stop
		case <-c.ctx.Done():
			return
		case msg, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))

			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}

			//sever sends the ticker and client will responsd to this ticker
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (c *Client) changeSubscription(channelID uuid.UUID, join bool) {
	c.hub.roomAction <- func() {
		if !c.hub.clients[c] {
			return
		}
		if !join {
			c.hub.leaveChannel(c, channelID)
			return
		}
		if channelID == uuid.Nil || c.membership == nil {
			return
		}
		ctx, cancel := context.WithTimeout(c.ctx, 2*time.Second)
		defer cancel()
		member, err := c.membership.IsMember(ctx, channelID, c.userID)
		event := "channel.join_denied"
		if err == nil && member {
			c.hub.joinChannel(c, channelID)
			event = "channel.joined"
		}
		payload, _ := json.Marshal(WSEvent{Event: event, Data: map[string]string{"channelId": channelID.String()}})
		c.hub.sendToClient(c, payload)
	}
}
