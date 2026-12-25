package insights

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const ProviderACP = "acp"

// ACPAgentInfo describes a known or detected local ACP-compatible AI agent.
type ACPAgentInfo struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Binary       string   `json:"binary"`
	BinaryPath   string   `json:"binary_path,omitempty"`
	Args         []string `json:"args"`
	Installed    bool     `json:"installed"`
	AgentName    string   `json:"agent_name,omitempty"`
	AgentVersion string   `json:"agent_version,omitempty"`
}

type acpRegistryEntry struct {
	ID          string
	Name        string
	Description string
	Binaries    []string
	Args        []string
}

// Known ACP-compatible agents ordered by seamless non-technical desktop experience.
var knownACPAgents = []acpRegistryEntry{
	{
		ID:          "agy",
		Name:        "Antigravity",
		Description: "Google Antigravity local agent (uses your signed-in account, no API key needed)",
		Binaries:    []string{"agy"},
		Args:        []string{"acp"},
	},
	{
		ID:          "claude-acp",
		Name:        "Claude Code (ACP)",
		Description: "Claude Code via official ACP adapter",
		Binaries:    []string{"claude-agent-acp", "claude-code-acp"},
		Args:        []string{},
	},
	{
		ID:          "codex-acp",
		Name:        "Codex (ACP)",
		Description: "OpenAI Codex via ACP adapter",
		Binaries:    []string{"codex-acp"},
		Args:        []string{},
	},
	{
		ID:          "gemini",
		Name:        "Gemini CLI",
		Description: "Google Gemini CLI native ACP mode",
		Binaries:    []string{"gemini"},
		Args:        []string{"--acp"},
	},
	{
		ID:          "opencode",
		Name:        "OpenCode",
		Description: "OpenCode native ACP server",
		Binaries:    []string{"opencode"},
		Args:        []string{"acp"},
	},
	{
		ID:          "kiro",
		Name:        "Kiro",
		Description: "Kiro CLI native ACP server",
		Binaries:    []string{"kiro-cli"},
		Args:        []string{"acp"},
	},
	{
		ID:          "commandcode",
		Name:        "Command Code",
		Description: "Command Code native ACP server (reuses your Command Code login)",
		Binaries:    []string{"commandcode"},
		Args:        []string{"acp"},
	},
	{
		ID:          "goose",
		Name:        "Goose",
		Description: "Block Goose native ACP server",
		Binaries:    []string{"goose"},
		Args:        []string{"acp"},
	},
	{
		ID:          "qwen",
		Name:        "Qwen Code",
		Description: "Qwen Code native ACP mode",
		Binaries:    []string{"qwen"},
		Args:        []string{"--acp"},
	},
	{
		ID:          "cline",
		Name:        "Cline",
		Description: "Cline native ACP mode",
		Binaries:    []string{"cline"},
		Args:        []string{"--acp"},
	},
}

// augmentedSearchDirs returns PATH entries plus standard user/Homebrew/NVM/npm install directories
// so macOS .app bundles (which start with a minimal PATH) still discover user-installed agents.
func augmentedSearchDirs() []string {
	var dirs []string
	seen := map[string]bool{}
	add := func(d string) {
		d = strings.TrimSpace(d)
		if d == "" || seen[d] {
			return
		}
		seen[d] = true
		dirs = append(dirs, d)
	}

	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		add(p)
	}

	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		if appData := os.Getenv("APPDATA"); appData != "" {
			add(filepath.Join(appData, "npm"))
		}
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			add(filepath.Join(localAppData, "Programs"))
			add(filepath.Join(localAppData, "Microsoft", "WinGet", "Links"))
		}
		if home != "" {
			add(filepath.Join(home, ".local", "bin"))
			add(filepath.Join(home, ".cargo", "bin"))
		}
	} else {
		if home != "" {
			add(filepath.Join(home, ".local", "bin"))
			add(filepath.Join(home, "bin"))
			add(filepath.Join(home, ".cargo", "bin"))
			add(filepath.Join(home, ".npm-global", "bin"))
			add(filepath.Join(home, ".bun", "bin"))
			add(filepath.Join(home, ".volta", "bin"))
			add(filepath.Join(home, "go", "bin"))

			// Include installed nvm node bin directories (newest first)
			if matches, err := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin")); err == nil && len(matches) > 0 {
				sort.Sort(sort.Reverse(sort.StringSlice(matches)))
				for _, m := range matches {
					add(m)
				}
			}
		}
		add("/opt/homebrew/bin")
		add("/usr/local/bin")
		add("/usr/bin")
	}

	return dirs
}

func augmentedPATH() string {
	return strings.Join(augmentedSearchDirs(), string(os.PathListSeparator))
}

func lookPathAugmented(binary string) string {
	if strings.ContainsAny(binary, `/\`) {
		if st, err := os.Stat(binary); err == nil && !st.IsDir() {
			return binary
		}
		return ""
	}
	exts := []string{""}
	if runtime.GOOS == "windows" {
		exts = []string{".exe", ".cmd", ".bat", ""}
	}
	for _, dir := range augmentedSearchDirs() {
		for _, ext := range exts {
			cand := filepath.Join(dir, binary+ext)
			st, err := os.Stat(cand)
			if err != nil || st.IsDir() {
				continue
			}
			if runtime.GOOS == "windows" || st.Mode()&0o111 != 0 {
				return cand
			}
		}
	}
	if p, err := exec.LookPath(binary); err == nil {
		return p
	}
	return ""
}

// DiscoverACPAgents scans the user's machine for installed ACP-compatible agents.
func DiscoverACPAgents() []ACPAgentInfo {
	out := make([]ACPAgentInfo, 0, len(knownACPAgents))
	for _, entry := range knownACPAgents {
		info := ACPAgentInfo{
			ID:          entry.ID,
			Name:        entry.Name,
			Description: entry.Description,
			Binary:      entry.Binaries[0],
			Args:        append([]string{}, entry.Args...),
		}
		for _, bin := range entry.Binaries {
			if resolved := lookPathAugmented(bin); resolved != "" {
				info.Binary = bin
				info.BinaryPath = resolved
				info.Installed = true
				break
			}
		}
		out = append(out, info)
	}
	return out
}

// ResolveACPAgent resolves an agent ID ("auto", "agy", "opencode", ...) or custom command string.
func ResolveACPAgent(agentID, customCmd string) (ACPAgentInfo, error) {
	if strings.TrimSpace(customCmd) != "" {
		fields := strings.Fields(strings.TrimSpace(customCmd))
		bin := fields[0]
		resolved := lookPathAugmented(bin)
		if resolved == "" {
			return ACPAgentInfo{}, fmt.Errorf("custom ACP command %q not found on this machine", bin)
		}
		return ACPAgentInfo{
			ID:         "custom",
			Name:       filepath.Base(bin),
			Binary:     bin,
			BinaryPath: resolved,
			Args:       fields[1:],
			Installed:  true,
		}, nil
	}

	agents := DiscoverACPAgents()
	target := strings.ToLower(strings.TrimSpace(agentID))
	if target == "" || target == "auto" {
		for _, a := range agents {
			if a.Installed {
				return a, nil
			}
		}
		return ACPAgentInfo{}, errors.New("no installed ACP-compatible AI agent was found on this machine (install Antigravity, OpenCode, Gemini CLI, Kiro, Claude Code ACP, or use Ollama/BYOK)")
	}

	for _, a := range agents {
		if strings.EqualFold(a.ID, target) || strings.EqualFold(a.Binary, target) || strings.EqualFold(a.Name, target) {
			if !a.Installed {
				return ACPAgentInfo{}, fmt.Errorf("%s (%s) is not installed on this machine", a.Name, a.Binary)
			}
			return a, nil
		}
	}

	// Fallback: treat target as a binary name if installed
	if resolved := lookPathAugmented(target); resolved != "" {
		return ACPAgentInfo{
			ID:         target,
			Name:       target,
			Binary:     target,
			BinaryPath: resolved,
			Args:       []string{"acp"},
			Installed:  true,
		}, nil
	}
	return ACPAgentInfo{}, fmt.Errorf("unknown ACP agent %q", agentID)
}

// --- JSON-RPC 2.0 Stdio ACP Client ---

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type acpClient struct {
	agent ACPAgentInfo

	mu           sync.Mutex
	cmd          *exec.Cmd
	stdin        io.WriteCloser
	scanner      *bufio.Scanner
	stderrBuf    bytes.Buffer
	nextID       int64
	initialized  bool
	agentName    string
	agentVersion string
	workDir      string
	ownsWorkDir  bool
}

// NewACPClient creates a ProviderClient backed by an installed ACP agent over stdio.
func NewACPClient(agent ACPAgentInfo) ProviderClient {
	return &acpClient{
		agent: agent,
	}
}

func (c *acpClient) Name() string { return ProviderACP }

func (c *acpClient) Model() string {
	if c.agentName != "" {
		if c.agentVersion != "" {
			return fmt.Sprintf("%s (%s)", c.agentName, c.agentVersion)
		}
		return c.agentName
	}
	return c.agent.Name
}

func (c *acpClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closeLocked()
}

func (c *acpClient) closeLocked() error {
	c.initialized = false
	if c.stdin != nil {
		_ = c.stdin.Close()
		c.stdin = nil
	}
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
		_ = c.cmd.Wait()
		c.cmd = nil
	}
	if c.ownsWorkDir && c.workDir != "" {
		_ = os.RemoveAll(c.workDir)
		c.workDir = ""
		c.ownsWorkDir = false
	}
	return nil
}

func (c *acpClient) ensureStartedLocked(ctx context.Context) error {
	if c.initialized && c.cmd != nil && c.cmd.Process != nil {
		return nil
	}
	_ = c.closeLocked()

	tmpDir, err := os.MkdirTemp("", "ig-scraper-acp-*")
	if err != nil {
		return err
	}
	absDir, err := filepath.Abs(tmpDir)
	if err != nil {
		absDir = tmpDir
	}
	c.workDir = absDir
	c.ownsWorkDir = true
	c.stderrBuf.Reset()

	bin := c.agent.BinaryPath
	if bin == "" {
		bin = c.agent.Binary
	}
	// Do not bind cmd to short request ctx if we want to reuse across calls;
	// instead enforce per-call cancellation explicitly and tear down on Close().
	cmd := exec.Command(bin, c.agent.Args...)
	cmd.Dir = c.workDir
	cmd.Env = append(os.Environ(), "PATH="+augmentedPATH())
	cmd.Stderr = &c.stderrBuf

	stdin, err := cmd.StdinPipe()
	if err != nil {
		_ = c.closeLocked()
		return fmt.Errorf("acp stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = c.closeLocked()
		return fmt.Errorf("acp stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		_ = c.closeLocked()
		return fmt.Errorf("start ACP agent %s: %w", c.agent.Name, err)
	}

	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)

	c.cmd = cmd
	c.stdin = stdin
	c.scanner = sc
	c.nextID = 0

	initRes, err := c.callLocked(ctx, "initialize", map[string]any{
		"protocolVersion": 1,
		"clientInfo": map[string]string{
			"name":    "ig-comments-scraper",
			"version": "3.0.0",
		},
		"clientCapabilities": map[string]any{
			"fs": map[string]bool{
				"readTextFile":  false,
				"writeTextFile": false,
			},
			"terminal": false,
		},
	}, nil)
	if err != nil {
		stderrMsg := strings.TrimSpace(c.stderrBuf.String())
		_ = c.closeLocked()
		if stderrMsg != "" {
			return fmt.Errorf("ACP initialize failed for %s: %w (stderr: %s)", c.agent.Name, err, truncateStr(stderrMsg, 220))
		}
		return fmt.Errorf("ACP initialize failed for %s: %w", c.agent.Name, err)
	}

	var parsed struct {
		AgentInfo struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"agentInfo"`
	}
	if json.Unmarshal(initRes, &parsed) == nil {
		c.agentName = strings.TrimSpace(parsed.AgentInfo.Name)
		c.agentVersion = strings.TrimSpace(parsed.AgentInfo.Version)
	}
	c.initialized = true
	return nil
}

func (c *acpClient) writeJSONLocked(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	_, err = c.stdin.Write(b)
	return err
}

func (c *acpClient) handleIncomingRequestLocked(msg rpcMessage) {
	// Safely reply to server-to-client requests so the agent never deadlocks.
	switch msg.Method {
	case "session/request_permission":
		_ = c.writeJSONLocked(map[string]any{
			"jsonrpc": "2.0",
			"id":      msg.ID,
			"result": map[string]any{
				"outcome": map[string]string{"outcome": "cancelled"},
			},
		})
	default:
		_ = c.writeJSONLocked(map[string]any{
			"jsonrpc": "2.0",
			"id":      msg.ID,
			"error": map[string]any{
				"code":    -32601,
				"message": "method not supported by read-only JSON insights client",
			},
		})
	}
}

func extractChunkText(paramsRaw json.RawMessage) string {
	var env struct {
		Update struct {
			SessionUpdate string          `json:"sessionUpdate"`
			Content       json.RawMessage `json:"content"`
		} `json:"update"`
	}
	if err := json.Unmarshal(paramsRaw, &env); err != nil {
		return ""
	}
	// Accept agent_message_chunk (and tolerate generic text update without sessionUpdate)
	if env.Update.SessionUpdate != "" && env.Update.SessionUpdate != "agent_message_chunk" {
		return ""
	}
	if len(env.Update.Content) == 0 {
		return ""
	}

	// Single ContentChunk object: {"type":"text","text":"..."}
	var single struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(env.Update.Content, &single) == nil && single.Text != "" {
		if single.Type == "" || single.Type == "text" {
			return single.Text
		}
	}

	// Array of ContentChunks: [{"type":"text","text":"..."}]
	var arr []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(env.Update.Content, &arr) == nil {
		var sb strings.Builder
		for _, item := range arr {
			if (item.Type == "" || item.Type == "text") && item.Text != "" {
				sb.WriteString(item.Text)
			}
		}
		return sb.String()
	}
	return ""
}

func (c *acpClient) callLocked(ctx context.Context, method string, params any, onChunk func(string)) (json.RawMessage, error) {
	c.nextID++
	reqID := c.nextID
	reqIDStr := fmt.Sprintf("%d", reqID)

	if err := c.writeJSONLocked(map[string]any{
		"jsonrpc": "2.0",
		"id":      reqID,
		"method":  method,
		"params":  params,
	}); err != nil {
		return nil, err
	}

	type lineRes struct {
		line string
		ok   bool
		err  error
	}

	for {
		ch := make(chan lineRes, 1)
		go func() {
			ok := c.scanner.Scan()
			ch <- lineRes{line: c.scanner.Text(), ok: ok, err: c.scanner.Err()}
		}()

		select {
		case <-ctx.Done():
			_ = c.closeLocked()
			return nil, ctx.Err()
		case r := <-ch:
			if !r.ok {
				if r.err != nil {
					return nil, r.err
				}
				return nil, fmt.Errorf("ACP agent %s closed stdout unexpectedly", c.agent.Name)
			}
			line := strings.TrimSpace(r.line)
			if line == "" || !strings.HasPrefix(line, "{") {
				continue
			}

			var msg rpcMessage
			if err := json.Unmarshal([]byte(line), &msg); err != nil {
				continue
			}

			// Notification from agent (no id)
			if len(msg.ID) == 0 && msg.Method != "" {
				if msg.Method == "session/update" && onChunk != nil {
					if txt := extractChunkText(msg.Params); txt != "" {
						onChunk(txt)
					}
				}
				continue
			}

			// Incoming request from agent (has both id and method)
			if len(msg.ID) > 0 && msg.Method != "" {
				c.handleIncomingRequestLocked(msg)
				continue
			}

			// Response matching our request ID
			idTrim := strings.Trim(strings.TrimSpace(string(msg.ID)), `"`)
			if idTrim == reqIDStr {
				if msg.Error != nil {
					return nil, fmt.Errorf("ACP error %d: %s", msg.Error.Code, msg.Error.Message)
				}
				return msg.Result, nil
			}
		}
	}
}

func (c *acpClient) TestConnection(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	testCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	if err := c.ensureStartedLocked(testCtx); err != nil {
		return "", err
	}
	label := c.Model()
	_ = c.closeLocked()
	return fmt.Sprintf("Attached to %s via ACP (ready — no API key needed)", label), nil
}

func (c *acpClient) CompleteJSON(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	callCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()

	if err := c.ensureStartedLocked(callCtx); err != nil {
		return "", err
	}

	sessRaw, err := c.callLocked(callCtx, "session/new", map[string]any{
		"cwd":        c.workDir,
		"mcpServers": []any{},
	}, nil)
	if err != nil {
		_ = c.closeLocked()
		return "", fmt.Errorf("ACP session/new failed: %w", err)
	}

	var sessRes struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(sessRaw, &sessRes); err != nil || sessRes.SessionID == "" {
		return "", fmt.Errorf("ACP session/new returned invalid sessionId: %s", string(sessRaw))
	}

	combinedPrompt := fmt.Sprintf("INSTRUCTIONS (STRICT — DO NOT USE TOOLS, DO NOT READ FILES, RETURN ONLY VALID JSON):\n%s\n\nTASK:\n%s",
		strings.TrimSpace(systemPrompt), strings.TrimSpace(userPrompt))

	var sb strings.Builder
	promptRes, err := c.callLocked(callCtx, "session/prompt", map[string]any{
		"sessionId": sessRes.SessionID,
		"prompt": []map[string]string{
			{"type": "text", "text": combinedPrompt},
		},
	}, func(chunk string) {
		sb.WriteString(chunk)
	})
	if err != nil {
		_ = c.closeLocked()
		return "", fmt.Errorf("ACP session/prompt failed: %w", err)
	}

	accumulated := strings.TrimSpace(sb.String())
	if accumulated == "" && len(promptRes) > 0 {
		// Fallback if an agent returns text directly inside session/prompt result
		var direct struct {
			Text    string `json:"text"`
			Content string `json:"content"`
		}
		if json.Unmarshal(promptRes, &direct) == nil {
			accumulated = strings.TrimSpace(direct.Text)
			if accumulated == "" {
				accumulated = strings.TrimSpace(direct.Content)
			}
		}
	}
	if accumulated == "" {
		return "", fmt.Errorf("ACP agent %s returned empty text response", c.Model())
	}
	return ExtractJSON(accumulated), nil
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

// VerifyACPAgent performs a live ACP initialize handshake and enriches info with AgentName/AgentVersion.
func VerifyACPAgent(ctx context.Context, info ACPAgentInfo) (ACPAgentInfo, string, error) {
	cl := NewACPClient(info).(*acpClient)
	defer cl.Close()

	testCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	cl.mu.Lock()
	err := cl.ensureStartedLocked(testCtx)
	name := cl.agentName
	ver := cl.agentVersion
	_ = cl.closeLocked()
	cl.mu.Unlock()
	if err != nil {
		return info, "", err
	}
	if name == "" {
		name = info.Name
	}
	info.AgentName = name
	info.AgentVersion = ver
	label := info.Name
	if name != "" {
		label = name
		if ver != "" {
			label = fmt.Sprintf("%s (%s)", name, ver)
		}
	}
	return info, fmt.Sprintf("Attached to %s via ACP (no API key needed)", label), nil
}
