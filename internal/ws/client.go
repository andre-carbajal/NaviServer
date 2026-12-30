package ws

import (
	"time"

	"naviserver/internal/logging"

	"github.com/gorilla/websocket"
)

const (
	writeWait = 10 * time.Second

	pongWait = 60 * time.Second

	pingPeriod = (pongWait * 9) / 10

	maxMessageSize = 512
)

var (
	newline                 = []byte{'\n'}
	consoleControlPrefix    = []byte("\x00NAVI_CONSOLE_CONTROL:")
	commandRejectedControl  = []byte(`{"type":"command_rejected","message":"Console command not sent: no server process is accepting console input."}`)
	commandForbiddenControl = []byte(`{"type":"command_rejected","message":"Console command not sent: missing console.write permission."}`)
)

type Client struct {
	hub *Hub

	conn *websocket.Conn

	canWrite bool

	replay  chan []byte
	ready   chan struct{}
	send    chan []byte
	control chan []byte
}

func (c *Client) readPump() {
	defer func() {
		select {
		case c.hub.unregister <- c:
		case <-c.hub.stop:
		}
		_ = c.conn.Close()
	}()
	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error { c.conn.SetReadDeadline(time.Now().Add(pongWait)); return nil })

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure, websocket.CloseNormalClosure) {
				logging.Component("ws").Warn("unexpected websocket close", "error", err)
			}
			break
		}
		if !c.canWrite {
			control := append(append([]byte(nil), consoleControlPrefix...), commandForbiddenControl...)
			select {
			case c.control <- control:
			default:
			}
			continue
		}
		if !c.hub.SendCommand(message) {
			control := append(append([]byte(nil), consoleControlPrefix...), commandRejectedControl...)
			select {
			case c.control <- control:
			default:
			}
		}
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()
	for {
		for {
			select {
			case message, ok := <-c.replay:
				if !ok {
					c.replay = nil
					break
				}
				c.conn.SetWriteDeadline(time.Now().Add(writeWait))
				w, err := c.conn.NextWriter(websocket.TextMessage)
				if err != nil {
					return
				}
				w.Write(message)

				for {
					n := len(c.replay)
					for range n {
						w.Write(newline)
						w.Write(<-c.replay)
					}
					n2 := len(c.send)
					for range n2 {
						w.Write(newline)
						w.Write(<-c.send)
					}

					if err := w.Close(); err != nil {
						return
					}
					break
				}
			default:
				goto NORMAL
			}
		}

	NORMAL:
		select {
		case message, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			w, err := c.conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			w.Write(message)

			n := len(c.send)
			for range n {
				w.Write(newline)
				w.Write(<-c.send)
			}

			if err := w.Close(); err != nil {
				return
			}
		case message := <-c.control:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
