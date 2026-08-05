package proxy

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"echwk/internal/logbuf"
	"echwk/internal/routing"
	"echwk/internal/telemetry"
	"echwk/internal/transport/ech"
)

type Server struct {
	listen  string
	routes  *routing.Engine
	ech     *ech.Client
	logs    *logbuf.Buffer
	tracker *telemetry.Tracker

	mu       sync.Mutex
	listener net.Listener
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

func New(listen string, routes *routing.Engine, echClient *ech.Client, logs *logbuf.Buffer, tracker *telemetry.Tracker) *Server {
	return &Server{listen: listen, routes: routes, ech: echClient, logs: logs, tracker: tracker}
}

func (s *Server) Start(parent context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener != nil {
		return errors.New("代理服务已经启动")
	}
	listener, err := net.Listen("tcp", s.listen)
	if err != nil {
		return fmt.Errorf("监听 %s 失败: %w", s.listen, err)
	}
	ctx, cancel := context.WithCancel(parent)
	s.listener, s.cancel = listener, cancel
	s.wg.Add(1)
	go s.acceptLoop(ctx, listener)
	s.logs.Info("混合代理已监听 %s", s.listen)
	return nil
}

func (s *Server) Stop() {
	s.mu.Lock()
	listener, cancel := s.listener, s.cancel
	s.listener, s.cancel = nil, nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if listener != nil {
		_ = listener.Close()
	}
	s.wg.Wait()
}

func (s *Server) acceptLoop(ctx context.Context, listener net.Listener) {
	defer s.wg.Done()
	for {
		conn, err := listener.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return
			default:
				s.logs.Warn("接受连接失败: %v", err)
				continue
			}
		}
		s.wg.Add(1)
		go func() { defer s.wg.Done(); s.handle(ctx, conn) }()
	}
}

func (s *Server) handle(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	reader := bufio.NewReader(conn)
	first, err := reader.Peek(1)
	if err != nil {
		return
	}
	switch first[0] {
	case 0x05:
		s.handleSOCKS5(ctx, conn, reader)
	case 'C', 'G', 'P', 'H', 'D', 'O', 'T':
		s.handleHTTP(ctx, conn, reader)
	default:
		s.logs.Warn("%s 使用了未知代理协议", conn.RemoteAddr())
	}
}

func (s *Server) handleSOCKS5(ctx context.Context, conn net.Conn, reader *bufio.Reader) {
	header := make([]byte, 2)
	if _, err := io.ReadFull(reader, header); err != nil || header[0] != 5 {
		return
	}
	methods := make([]byte, int(header[1]))
	if _, err := io.ReadFull(reader, methods); err != nil {
		return
	}
	noAuth := false
	for _, method := range methods {
		if method == 0 {
			noAuth = true
			break
		}
	}
	if !noAuth {
		_, _ = conn.Write([]byte{5, 0xff})
		return
	}
	if _, err := conn.Write([]byte{5, 0}); err != nil {
		return
	}

	request := make([]byte, 4)
	if _, err := io.ReadFull(reader, request); err != nil || request[0] != 5 {
		return
	}
	if request[1] != 1 {
		_, _ = conn.Write([]byte{5, 7, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	host, err := readSOCKSAddress(reader, request[3])
	if err != nil {
		_, _ = conn.Write([]byte{5, 8, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	portBytes := make([]byte, 2)
	if _, err := io.ReadFull(reader, portBytes); err != nil {
		return
	}
	port := fmt.Sprintf("%d", binary.BigEndian.Uint16(portBytes))
	target := net.JoinHostPort(host, port)
	if err := s.routeAndPipe(ctx, conn, reader, host, port, target, func() error {
		_, err := conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
		return err
	}); err != nil {
		_, _ = conn.Write([]byte{5, 4, 0, 1, 0, 0, 0, 0, 0, 0})
	}
}

func readSOCKSAddress(reader io.Reader, atyp byte) (string, error) {
	switch atyp {
	case 1:
		data := make([]byte, 4)
		if _, err := io.ReadFull(reader, data); err != nil {
			return "", err
		}
		return net.IP(data).String(), nil
	case 3:
		length := []byte{0}
		if _, err := io.ReadFull(reader, length); err != nil {
			return "", err
		}
		data := make([]byte, int(length[0]))
		if _, err := io.ReadFull(reader, data); err != nil {
			return "", err
		}
		return string(data), nil
	case 4:
		data := make([]byte, 16)
		if _, err := io.ReadFull(reader, data); err != nil {
			return "", err
		}
		return net.IP(data).String(), nil
	default:
		return "", errors.New("不支持的 SOCKS5 地址类型")
	}
}

func (s *Server) handleHTTP(ctx context.Context, conn net.Conn, reader *bufio.Reader) {
	req, err := http.ReadRequest(reader)
	if err != nil {
		return
	}
	if req.Body != nil {
		defer req.Body.Close()
	}
	removeProxyHeaders(req.Header)

	if req.Method == http.MethodConnect {
		target := req.Host
		if !hasPort(target) {
			target = net.JoinHostPort(target, "443")
		}
		host, port, err := net.SplitHostPort(target)
		if err != nil {
			writeHTTPError(conn, http.StatusBadRequest)
			return
		}
		err = s.routeAndPipe(ctx, conn, reader, host, port, target, func() error {
			_, writeErr := io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
			return writeErr
		})
		if err != nil {
			writeHTTPError(conn, http.StatusBadGateway)
		}
		return
	}

	target := req.URL.Host
	if target == "" {
		target = req.Host
	}
	if !hasPort(target) {
		target = net.JoinHostPort(target, "80")
	}
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		writeHTTPError(conn, http.StatusBadRequest)
		return
	}

	decision := s.routes.Match(ctx, routing.Metadata{Host: host, Port: port})
	remote, err := s.dial(ctx, target, decision.Action)
	if err != nil {
		writeHTTPError(conn, http.StatusBadGateway)
		s.logs.Warn("%s -> %s 失败: %v", conn.RemoteAddr(), target, err)
		return
	}
	defer remote.Close()
	id := s.tracker.Start(conn.RemoteAddr().String(), target, host, decision.Rule, decision.Action)
	defer s.tracker.Finish(id)
	_ = conn.SetDeadline(time.Time{})
	req.RequestURI = ""
	if err := req.Write(&countingWriter{Writer: remote, add: func(n int) { s.tracker.AddUpload(id, n) }}); err != nil {
		return
	}
	s.pipe(ctx, conn, reader, remote, id)
}

func (s *Server) routeAndPipe(ctx context.Context, conn net.Conn, reader io.Reader, host, port, target string, acknowledge func() error) error {
	decision := s.routes.Match(ctx, routing.Metadata{Host: host, Port: port})
	remote, err := s.dial(ctx, target, decision.Action)
	if err != nil {
		s.logs.Warn("%s -> %s [%s] 连接失败: %v", conn.RemoteAddr(), target, decision.Action, err)
		return err
	}
	defer remote.Close()
	if err := acknowledge(); err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Time{})
	id := s.tracker.Start(conn.RemoteAddr().String(), target, host, decision.Rule, decision.Action)
	defer s.tracker.Finish(id)
	s.logs.Info("%s -> %s · %s · %s", conn.RemoteAddr(), target, decision.Rule, decision.Action)
	s.pipe(ctx, conn, reader, remote, id)
	return nil
}

func (s *Server) dial(ctx context.Context, target, action string) (net.Conn, error) {
	switch action {
	case "DIRECT":
		return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", target)
	case "ECH":
		return s.ech.Dial(ctx, target)
	case "REJECT":
		return nil, errors.New("连接被规则拒绝")
	default:
		return nil, fmt.Errorf("未知路由动作: %s", action)
	}
}

func (s *Server) pipe(ctx context.Context, client net.Conn, clientReader io.Reader, remote net.Conn, id uint64) {
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(&countingWriter{Writer: remote, add: func(n int) { s.tracker.AddUpload(id, n) }}, clientReader)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(&countingWriter{Writer: client, add: func(n int) { s.tracker.AddDownload(id, n) }}, remote)
		done <- struct{}{}
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
	_ = client.Close()
	_ = remote.Close()
	<-done
}

type countingWriter struct {
	io.Writer
	add func(int)
}

func (w *countingWriter) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	w.add(n)
	return n, err
}

func removeProxyHeaders(header http.Header) {
	header.Del("Proxy-Connection")
	header.Del("Proxy-Authorization")
}

func hasPort(address string) bool {
	if _, _, err := net.SplitHostPort(address); err == nil {
		return true
	}
	if ip, err := netip.ParseAddr(address); err == nil && ip.Is6() {
		return false
	}
	return strings.Count(address, ":") == 1
}

func writeHTTPError(conn net.Conn, status int) {
	_, _ = fmt.Fprintf(conn, "HTTP/1.1 %d %s\r\nConnection: close\r\nContent-Length: 0\r\n\r\n", status, http.StatusText(status))
}
