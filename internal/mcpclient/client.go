// Package mcpclient runs an external Model Context Protocol server over
// stdio. It intentionally exposes only discovery and tool calls; ArcMD's own
// MCP server lives in internal/agentmcp and is the opposite direction.
package mcpclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const protocolVersion = "2024-11-05"

// ServerConfig describes a stdio MCP server.
type ServerConfig struct {
	Command       string            `json:"command"`
	Args          []string          `json:"args,omitempty"`
	Env           map[string]string `json:"env,omitempty"`
	Cwd           string            `json:"cwd,omitempty"`
	Timeout       time.Duration     `json:"-"`
	ClientVersion string            `json:"-"`
}

// Tool is one tool advertised by tools/list.
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

// Content is one content block returned by tools/call.
type Content struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// CallResult is the useful part of a tools/call result.
type CallResult struct {
	Content           []Content       `json:"content,omitempty"`
	StructuredContent json.RawMessage `json:"structuredContent,omitempty"`
	IsError           bool            `json:"isError,omitempty"`
	Raw               json.RawMessage `json:"-"`
}

// JSON returns structuredContent when present, otherwise the first text
// content that is valid JSON. It is the shape most task sources need.
func (r CallResult) JSON() (json.RawMessage, error) {
	if len(bytes.TrimSpace(r.StructuredContent)) > 0 {
		return r.StructuredContent, nil
	}
	for _, c := range r.Content {
		if c.Type != "text" {
			continue
		}
		text := strings.TrimSpace(c.Text)
		if json.Valid([]byte(text)) {
			return json.RawMessage(text), nil
		}
	}
	return nil, errors.New("MCP result has no JSON content")
}

// Client is one live stdio MCP session.
type Client struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	stderr *bytes.Buffer

	mu     sync.Mutex
	callMu sync.Mutex
	nextID int
	closed bool
}

// Start launches a server and performs the MCP initialize handshake.
func Start(ctx context.Context, cfg ServerConfig) (*Client, error) {
	if strings.TrimSpace(cfg.Command) == "" {
		return nil, errors.New("MCP command is empty")
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	cmd := exec.Command(cfg.Command, cfg.Args...)
	cmd.Dir = cfg.Cwd
	if len(cfg.Env) > 0 {
		env := cmd.Environ()
		for k, v := range cfg.Env {
			env = append(env, k+"="+v)
		}
		cmd.Env = env
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, err
	}
	c := &Client{cmd: cmd, stdin: stdin, stdout: bufio.NewReaderSize(stdout, 256*1024), stderr: stderr}
	initCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	clientVersion := strings.TrimSpace(cfg.ClientVersion)
	if clientVersion == "" {
		clientVersion = "dev"
	}
	if _, err := c.call(initCtx, "initialize", map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo": map[string]any{
			"name":    "ArcMD",
			"version": clientVersion,
		},
	}); err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("MCP initialize: %w", err)
	}
	if err := c.notify(initCtx, "notifications/initialized", map[string]any{}); err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("MCP initialized notification: %w", err)
	}
	return c, nil
}

// Close terminates the server and releases its pipes.
func (c *Client) Close() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	c.mu.Unlock()
	_ = c.stdin.Close()
	if c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
	return c.cmd.Wait()
}

// ListTools asks the server for its tool catalogue.
func (c *Client) ListTools(ctx context.Context) ([]Tool, error) {
	res, err := c.call(ctx, "tools/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	var out struct {
		Tools []Tool `json:"tools"`
	}
	if err := json.Unmarshal(res, &out); err != nil {
		return nil, fmt.Errorf("decode tools/list: %w", err)
	}
	return out.Tools, nil
}

// CallTool invokes one tool. The arguments are JSON-encoded before sending.
func (c *Client) CallTool(ctx context.Context, name string, args any) (CallResult, error) {
	if strings.TrimSpace(name) == "" {
		return CallResult{}, errors.New("MCP tool name is empty")
	}
	if args == nil {
		args = map[string]any{}
	}
	res, err := c.call(ctx, "tools/call", map[string]any{
		"name":      name,
		"arguments": args,
	})
	if err != nil {
		return CallResult{}, err
	}
	var out CallResult
	if err := json.Unmarshal(res, &out); err != nil {
		return CallResult{}, fmt.Errorf("decode tools/call: %w", err)
	}
	out.Raw = append(json.RawMessage(nil), res...)
	if out.IsError {
		var text []string
		for _, c := range out.Content {
			if c.Type == "text" && strings.TrimSpace(c.Text) != "" {
				text = append(text, strings.TrimSpace(c.Text))
			}
		}
		if len(text) > 0 {
			return out, errors.New(strings.Join(text, "\n"))
		}
		return out, errors.New("MCP tool returned an error")
	}
	return out, nil
}

func (c *Client) notify(ctx context.Context, method string, params any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return errors.New("MCP client is closed")
	}
	msg := map[string]any{
		"jsonrpc": "2.0",
		"method":  method,
	}
	if params != nil {
		msg["params"] = params
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := c.stdin.Write(append(raw, '\n')); err != nil {
		return err
	}
	return nil
}

func (c *Client) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	// One request at a time keeps a reply from being consumed by the wrong
	// waiter; the client only ever has a handful of sequential calls.
	c.callMu.Lock()
	defer c.callMu.Unlock()
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, errors.New("MCP client is closed")
	}
	c.nextID++
	id := c.nextID
	msg := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
	}
	if params != nil {
		msg["params"] = params
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	if _, err := c.stdin.Write(append(raw, '\n')); err != nil {
		c.mu.Unlock()
		return nil, err
	}
	c.mu.Unlock()

	type readReply struct {
		raw json.RawMessage
		err error
	}
	replies := make(chan readReply, 1)
	go func() {
		raw, err := c.readReply(id)
		replies <- readReply{raw: raw, err: err}
	}()
	select {
	case <-ctx.Done():
		_ = c.Close()
		return nil, ctx.Err()
	case rep := <-replies:
		return rep.raw, rep.err
	}
}

func (c *Client) readReply(id int) (json.RawMessage, error) {
	for {
		raw, err := c.readMessage()
		if err != nil {
			if c.stderr != nil && c.stderr.Len() > 0 {
				return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(c.stderr.String()))
			}
			return nil, err
		}
		var envelope struct {
			ID     json.RawMessage `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil {
			continue
		}
		if len(envelope.ID) == 0 {
			continue // notification
		}
		var got int
		if err := json.Unmarshal(envelope.ID, &got); err != nil || got != id {
			continue
		}
		if envelope.Error != nil {
			return nil, fmt.Errorf("MCP %d: %s", envelope.Error.Code, envelope.Error.Message)
		}
		return envelope.Result, nil
	}
}

func (c *Client) readMessage() (json.RawMessage, error) {
	line, err := c.stdout.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if !strings.HasPrefix(strings.ToLower(line), "content-length:") {
		if strings.TrimSpace(line) == "" {
			return c.readMessage()
		}
		if !json.Valid([]byte(line)) {
			return nil, fmt.Errorf("invalid MCP JSON: %s", line)
		}
		return json.RawMessage(line), nil
	}
	lengthText := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(line), "content-length:"))
	n, err := strconv.Atoi(lengthText)
	if err != nil || n < 0 || n > 32<<20 {
		return nil, fmt.Errorf("invalid MCP Content-Length %q", lengthText)
	}
	for {
		h, err := c.stdout.ReadString('\n')
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(h) == "" {
			break
		}
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(c.stdout, buf); err != nil {
		return nil, err
	}
	if !json.Valid(buf) {
		return nil, errors.New("invalid framed MCP JSON")
	}
	return json.RawMessage(buf), nil
}
