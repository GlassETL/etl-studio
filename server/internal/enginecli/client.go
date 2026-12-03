package enginecli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Client wraps the ETL Engine CLI. Studio never reimplements validation or execution.
type Client struct {
	Bin string
}

type ValidateResult struct {
	OK      bool            `json:"ok"`
	Message string          `json:"message"`
	Issues  json.RawMessage `json:"issues,omitempty"`
	Stderr  string          `json:"-"`
}

func (c *Client) exists() error {
	if c.Bin == "" {
		return fmt.Errorf("未配置引擎可执行文件")
	}
	if _, err := os.Stat(c.Bin); err != nil {
		return fmt.Errorf("找不到引擎可执行文件 %s：%w", c.Bin, err)
	}
	return nil
}

func (c *Client) run(ctx context.Context, args ...string) (stdout, stderr string, err error) {
	if err := c.exists(); err != nil {
		return "", "", err
	}
	cmd := exec.CommandContext(ctx, c.Bin, args...)
	var out, er bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &er
	err = cmd.Run()
	return out.String(), er.String(), err
}

func (c *Client) Version(ctx context.Context) (string, error) {
	out, errOut, err := c.run(ctx, "version")
	if err != nil {
		return "", fmt.Errorf("引擎 version 失败：%w %s", err, strings.TrimSpace(errOut))
	}
	return strings.TrimSpace(out), nil
}

func (c *Client) NodesList(ctx context.Context) (json.RawMessage, error) {
	out, errOut, err := c.run(ctx, "nodes", "list", "--json")
	if err != nil {
		return nil, fmt.Errorf("列出节点失败：%w %s", err, strings.TrimSpace(errOut))
	}
	raw := json.RawMessage(strings.TrimSpace(out))
	if !json.Valid(raw) {
		return nil, fmt.Errorf("引擎节点目录不是合法 JSON")
	}
	return raw, nil
}

func (c *Client) NodesDescribe(ctx context.Context, typ string, version int) (json.RawMessage, error) {
	out, errOut, err := c.run(ctx, "nodes", "describe", typ, "--version", fmt.Sprintf("%d", version), "--json")
	if err != nil {
		return nil, fmt.Errorf("读取节点定义失败：%w %s", err, strings.TrimSpace(errOut))
	}
	raw := json.RawMessage(strings.TrimSpace(out))
	if !json.Valid(raw) {
		return nil, fmt.Errorf("引擎节点定义不是合法 JSON")
	}
	return raw, nil
}

func (c *Client) Validate(ctx context.Context, workflowPath string, allowedDirs ...string) ValidateResult {
	args := []string{"validate", workflowPath}
	for _, d := range allowedDirs {
		args = append(args, "--allowed-dir", d)
	}
	out, errOut, err := c.run(ctx, args...)
	msg := strings.TrimSpace(out + "\n" + errOut)
	if err != nil {
		return ValidateResult{OK: false, Message: firstLine(msg), Stderr: errOut}
	}
	return ValidateResult{OK: true, Message: firstLine(msg)}
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

// Command builds an etl run command. The caller owns process lifecycle and cancellation.
func (c *Client) RunCommand(ctx context.Context, workflowPath, workspace string, allowedDirs []string, extra ...string) (*exec.Cmd, error) {
	if err := c.exists(); err != nil {
		return nil, err
	}
	args := []string{"run", workflowPath, "--workspace", workspace}
	for _, d := range allowedDirs {
		args = append(args, "--allowed-dir", d)
	}
	args = append(args, extra...)
	return exec.CommandContext(ctx, c.Bin, args...), nil
}

func Ping(bin string) string {
	if bin == "" {
		return "unconfigured"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	c := &Client{Bin: bin}
	if _, err := c.Version(ctx); err != nil {
		return "error: " + err.Error()
	}
	return "ok"
}

func (c *Client) command(ctx context.Context, extraEnv []string, args ...string) (*exec.Cmd, error) {
	if err := c.exists(); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, c.Bin, args...)
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	return cmd, nil
}

type ExecResult struct {
	Stdout string
	Stderr string
	Err    error
}

func (c *Client) RunArgs(ctx context.Context, extraEnv []string, args ...string) ExecResult {
	cmd, err := c.command(ctx, extraEnv, args...)
	if err != nil {
		return ExecResult{Err: err}
	}
	var out, er bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &er
	err = cmd.Run()
	return ExecResult{Stdout: out.String(), Stderr: er.String(), Err: err}
}

func (c *Client) Preview(ctx context.Context, workflowPath, node, port string, limit int, workspace string, allowed []string, extraEnv []string) (json.RawMessage, string, error) {
	args := []string{"preview", workflowPath, "--node", node, "--port", port, "--limit", fmt.Sprintf("%d", limit), "--workspace", workspace}
	for _, d := range allowed {
		args = append(args, "--allowed-dir", d)
	}
	res := c.RunArgs(ctx, extraEnv, args...)
	combined := strings.TrimSpace(res.Stdout + "\n" + res.Stderr)
	if res.Err != nil {
		return nil, firstLine(combined), fmt.Errorf("%s", firstLine(combined))
	}
	raw := json.RawMessage(strings.TrimSpace(res.Stdout))
	if !json.Valid(raw) {
		return nil, firstLine(combined), fmt.Errorf("引擎预览结果不是合法 JSON")
	}
	return raw, "", nil
}

func (c *Client) TestConnection(ctx context.Context, connectionsPath, id string, extraEnv []string) (ok bool, message string) {
	res := c.RunArgs(ctx, extraEnv, "connections", "test", id, "--connections", connectionsPath, "--timeout", "8s")
	msg := firstLine(strings.TrimSpace(res.Stdout + "\n" + res.Stderr))
	if res.Err != nil {
		if msg == "" {
			msg = "连接测试失败"
		}
		return false, msg
	}
	if msg == "" {
		msg = "连接成功"
	}
	return true, msg
}

func (c *Client) RunsPreview(ctx context.Context, runID, workflowID, node, port string, limit int, workspace string) (json.RawMessage, string, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	args := []string{"runs", "preview", runID, "--node", node, "--port", port, "--limit", fmt.Sprintf("%d", limit), "--workspace", workspace}
	if workflowID != "" {
		args = append(args, "--workflow", workflowID)
	}
	res := c.RunArgs(ctx, nil, args...)
	combined := strings.TrimSpace(res.Stdout + "\n" + res.Stderr)
	if res.Err != nil {
		return nil, firstLine(combined), fmt.Errorf("%s", firstLine(combined))
	}
	raw := json.RawMessage(strings.TrimSpace(res.Stdout))
	if !json.Valid(raw) {
		return nil, firstLine(combined), fmt.Errorf("引擎历史预览结果不是合法 JSON")
	}
	return raw, "", nil
}

func (c *Client) RunsPin(ctx context.Context, runID, workflowID, workspace string, pin bool) error {
	cmdName := "pin"
	if !pin {
		cmdName = "unpin"
	}
	args := []string{"runs", cmdName, runID, "--workspace", workspace}
	if workflowID != "" {
		args = append(args, "--workflow", workflowID)
	}
	res := c.RunArgs(ctx, nil, args...)
	if res.Err != nil {
		msg := firstLine(strings.TrimSpace(res.Stdout + "\n" + res.Stderr))
		if msg == "" {
			msg = res.Err.Error()
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}

func (c *Client) ResumeCommand(ctx context.Context, parentEngineRunID, fromNode, workflowPath, workspace string, allowedDirs []string) (*exec.Cmd, error) {
	if err := c.exists(); err != nil {
		return nil, err
	}
	args := []string{"resume", parentEngineRunID, "--from", fromNode, "--workflow-file", workflowPath, "--workspace", workspace}
	for _, d := range allowedDirs {
		args = append(args, "--allowed-dir", d)
	}
	return exec.CommandContext(ctx, c.Bin, args...), nil
}
