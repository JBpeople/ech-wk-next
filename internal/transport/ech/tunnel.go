package ech

import (
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type tunnelConn struct {
	ws      *websocket.Conn
	writeMu sync.Mutex
	reader  io.Reader
	closed  bool
	closeMu sync.Mutex
}

func newTunnelConn(ws *websocket.Conn) net.Conn { return &tunnelConn{ws: ws} }

func (c *tunnelConn) Read(p []byte) (int, error) {
	for {
		if c.reader != nil {
			n, err := c.reader.Read(p)
			if err == io.EOF {
				c.reader = nil
				if n > 0 {
					return n, nil
				}
				continue
			}
			return n, err
		}
		messageType, reader, err := c.ws.NextReader()
		if err != nil {
			return 0, err
		}
		if messageType == websocket.TextMessage {
			message, readErr := io.ReadAll(reader)
			if readErr != nil {
				return 0, readErr
			}
			text := string(message)
			if text == "CLOSE" {
				return 0, io.EOF
			}
			if strings.HasPrefix(text, "ERROR:") {
				return 0, errors.New(strings.TrimPrefix(text, "ERROR:"))
			}
			continue
		}
		c.reader = reader
	}
}

func (c *tunnelConn) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := c.ws.WriteMessage(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *tunnelConn) Close() error {
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	c.writeMu.Lock()
	_ = c.ws.WriteMessage(websocket.TextMessage, []byte("CLOSE"))
	c.writeMu.Unlock()
	return c.ws.Close()
}

func (c *tunnelConn) LocalAddr() net.Addr  { return c.ws.LocalAddr() }
func (c *tunnelConn) RemoteAddr() net.Addr { return c.ws.RemoteAddr() }
func (c *tunnelConn) SetDeadline(t time.Time) error {
	return c.ws.UnderlyingConn().SetDeadline(t)
}
func (c *tunnelConn) SetReadDeadline(t time.Time) error {
	return c.ws.SetReadDeadline(t)
}
func (c *tunnelConn) SetWriteDeadline(t time.Time) error {
	return c.ws.SetWriteDeadline(t)
}
