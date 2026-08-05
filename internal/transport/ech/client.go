package ech

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"echwk/internal/config"
	"echwk/internal/logbuf"
	"github.com/gorilla/websocket"
)

const typeHTTPS = 65

type Client struct {
	worker  config.WorkerProfile
	logs    *logbuf.Buffer
	mu      sync.RWMutex
	echList []byte
}

func NewClient(worker config.WorkerProfile, logs *logbuf.Buffer) *Client {
	return &Client{worker: worker, logs: logs}
}

func (c *Client) Prepare(ctx context.Context) error {
	c.logs.Info("正在获取 ECH 配置：%s", c.worker.ECHDomain)
	encoded, err := queryHTTPSRecord(ctx, c.worker.ECHDomain, c.worker.DoH)
	if err != nil {
		return fmt.Errorf("ECH DNS 查询失败: %w", err)
	}
	if encoded == "" {
		return errors.New("HTTPS 记录中没有找到 ECH 参数")
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return fmt.Errorf("ECH 参数解码失败: %w", err)
	}
	c.mu.Lock()
	c.echList = append([]byte(nil), raw...)
	c.mu.Unlock()
	c.logs.Info("ECH 配置已加载（%d 字节）", len(raw))
	return nil
}

func (c *Client) Dial(ctx context.Context, target string) (net.Conn, error) {
	ws, err := c.dialWebSocket(ctx)
	if err != nil {
		return nil, err
	}
	if err := ws.WriteMessage(websocket.TextMessage, []byte("CONNECT:"+target+"|")); err != nil {
		_ = ws.Close()
		return nil, err
	}
	_, message, err := ws.ReadMessage()
	if err != nil {
		_ = ws.Close()
		return nil, err
	}
	response := string(message)
	if response != "CONNECTED" {
		_ = ws.Close()
		if strings.HasPrefix(response, "ERROR:") {
			return nil, errors.New(strings.TrimPrefix(response, "ERROR:"))
		}
		return nil, fmt.Errorf("Worker 返回了未知响应: %s", response)
	}
	return newTunnelConn(ws), nil
}

func (c *Client) Test(ctx context.Context) (time.Duration, error) {
	started := time.Now()
	ws, err := c.dialWebSocket(ctx)
	if err != nil {
		return 0, err
	}
	_ = ws.Close()
	return time.Since(started), nil
}

func (c *Client) dialWebSocket(ctx context.Context) (*websocket.Conn, error) {
	host, port, path, err := parseServerAddr(c.worker.Server)
	if err != nil {
		return nil, err
	}
	c.mu.RLock()
	echList := append([]byte(nil), c.echList...)
	c.mu.RUnlock()
	if len(echList) == 0 {
		return nil, errors.New("ECH 配置尚未加载")
	}

	roots, err := x509.SystemCertPool()
	if err != nil {
		return nil, fmt.Errorf("加载系统根证书失败: %w", err)
	}
	tlsConfig := &tls.Config{
		MinVersion:                     tls.VersionTLS13,
		ServerName:                     host,
		RootCAs:                        roots,
		EncryptedClientHelloConfigList: echList,
		EncryptedClientHelloRejectionVerify: func(tls.ConnectionState) error {
			return errors.New("服务器拒绝 ECH")
		},
	}

	dialer := websocket.Dialer{
		TLSClientConfig:  tlsConfig,
		HandshakeTimeout: 10 * time.Second,
	}
	if c.worker.Token != "" {
		dialer.Subprotocols = []string{c.worker.Token}
	}
	if c.worker.ServerIP != "" {
		dialer.NetDialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, net.JoinHostPort(c.worker.ServerIP, port))
		}
	}
	wsURL := fmt.Sprintf("wss://%s:%s%s", host, port, path)
	ws, _, err := dialer.DialContext(ctx, wsURL, nil)
	return ws, err
}

func parseServerAddr(address string) (host, port, path string, err error) {
	address = strings.TrimSpace(address)
	path = "/"
	if strings.Contains(address, "://") {
		u, parseErr := url.Parse(address)
		if parseErr != nil {
			return "", "", "", parseErr
		}
		address = u.Host
		if u.Path != "" {
			path = u.EscapedPath()
		}
	}
	if slash := strings.Index(address, "/"); slash >= 0 {
		path, address = address[slash:], address[:slash]
	}
	host, port, err = net.SplitHostPort(address)
	if err != nil {
		return "", "", "", fmt.Errorf("节点地址必须使用 host:port 格式: %w", err)
	}
	return host, port, path, nil
}

func queryHTTPSRecord(ctx context.Context, domain, doh string) (string, error) {
	if !strings.HasPrefix(doh, "https://") && !strings.HasPrefix(doh, "http://") {
		doh = "https://" + doh
	}
	u, err := url.Parse(doh)
	if err != nil {
		return "", err
	}
	query := buildDNSQuery(domain, typeHTTPS)
	params := u.Query()
	params.Set("dns", base64.RawURLEncoding.EncodeToString(query))
	u.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/dns-message")
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("DoH 返回 HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return parseDNSResponse(body)
}

func buildDNSQuery(domain string, qtype uint16) []byte {
	query := []byte{0, 1, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, label := range strings.Split(strings.TrimSuffix(domain, "."), ".") {
		query = append(query, byte(len(label)))
		query = append(query, label...)
	}
	return append(query, 0, byte(qtype>>8), byte(qtype), 0, 1)
}

func parseDNSResponse(response []byte) (string, error) {
	if len(response) < 12 {
		return "", errors.New("DNS 响应过短")
	}
	answers := int(binary.BigEndian.Uint16(response[6:8]))
	offset, err := skipDNSName(response, 12)
	if err != nil || offset+4 > len(response) {
		return "", errors.New("DNS 问题段损坏")
	}
	offset += 4
	for i := 0; i < answers; i++ {
		offset, err = skipDNSName(response, offset)
		if err != nil || offset+10 > len(response) {
			break
		}
		rrType := binary.BigEndian.Uint16(response[offset : offset+2])
		length := int(binary.BigEndian.Uint16(response[offset+8 : offset+10]))
		offset += 10
		if offset+length > len(response) {
			break
		}
		if rrType == typeHTTPS {
			if ech := parseHTTPSRecord(response[offset : offset+length]); ech != "" {
				return ech, nil
			}
		}
		offset += length
	}
	return "", nil
}

func skipDNSName(data []byte, offset int) (int, error) {
	for offset < len(data) {
		length := int(data[offset])
		if length == 0 {
			return offset + 1, nil
		}
		if length&0xc0 == 0xc0 {
			if offset+1 >= len(data) {
				return 0, io.ErrUnexpectedEOF
			}
			return offset + 2, nil
		}
		offset += 1 + length
	}
	return 0, io.ErrUnexpectedEOF
}

func parseHTTPSRecord(data []byte) string {
	if len(data) < 3 {
		return ""
	}
	offset, err := skipDNSName(data, 2)
	if err != nil {
		return ""
	}
	for offset+4 <= len(data) {
		key := binary.BigEndian.Uint16(data[offset : offset+2])
		length := int(binary.BigEndian.Uint16(data[offset+2 : offset+4]))
		offset += 4
		if offset+length > len(data) {
			return ""
		}
		if key == 5 {
			return base64.StdEncoding.EncodeToString(data[offset : offset+length])
		}
		offset += length
	}
	return ""
}
