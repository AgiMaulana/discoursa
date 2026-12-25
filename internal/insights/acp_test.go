package insights

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/models"
)

// TestACPHelperProcess acts as a real stdio JSON-RPC 2.0 ACP agent when invoked
// with GO_WANT_ACP_HELPER=1 by TestACPClientEndToEnd.
func TestACPHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_ACP_HELPER") != "1" {
		return
	}
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(os.Stdout)

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var msg rpcMessage
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			continue
		}

		switch msg.Method {
		case "initialize":
			_ = enc.Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      msg.ID,
				"result": map[string]any{
					"protocolVersion": 1,
					"agentInfo": map[string]string{
						"name":    "Mock ACP Agent",
						"version": "1.0.0",
					},
				},
			})

		case "session/new":
			_ = enc.Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      msg.ID,
				"result": map[string]any{
					"sessionId": "sess_mock_123",
				},
			})

		case "session/prompt":
			promptStr := string(msg.Params)

			// Exercise server-to-client permission callback to verify client never deadlocks
			_ = enc.Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      999,
				"method":  "session/request_permission",
				"params":  map[string]any{"sessionId": "sess_mock_123"},
			})
			// Read client's permission response before streaming chunks
			if !sc.Scan() {
				os.Exit(2)
			}

			var answer string
			switch {
			case strings.Contains(promptStr, "define 5 to 8"):
				answer = `{"aspects": ["Product Quality", "Pricing"]}`
			case strings.Contains(promptStr, "executive_summary"):
				answer = `{"executive_summary":["Audience loves the product via ACP"],"pinned_faq":"Check our link in bio!","reply_templates":[{"question":"Price?","suggested_copy":"$25"}],"team_actions":{"community":["Pin FAQ"],"content":["Share more demos"],"product":["Keep stock up"]}}`
			default:
				answer = `{"annotations":[{"id":"1","polarity":"positive","emotion":"loved","aspects":["Product Quality"],"driver":"Loves build quality","is_question":false,"is_risk_flag":false,"confidence":0.94}]}`
			}

			// Stream in two chunks via session/update (agent_message_chunk)
			mid := len(answer) / 2
			for _, chunk := range []string{answer[:mid], answer[mid:]} {
				_ = enc.Encode(map[string]any{
					"jsonrpc": "2.0",
					"method":  "session/update",
					"params": map[string]any{
						"sessionId": "sess_mock_123",
						"update": map[string]any{
							"sessionUpdate": "agent_message_chunk",
							"content": map[string]string{
								"type": "text",
								"text": chunk,
							},
						},
					},
				})
			}

			_ = enc.Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      msg.ID,
				"result":  map[string]string{"stopReason": "end_turn"},
			})
		}
	}
	os.Exit(0)
}

func TestACPClientEndToEnd(t *testing.T) {
	t.Setenv("GO_WANT_ACP_HELPER", "1")
	selfBin, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	mockAgent := ACPAgentInfo{
		ID:         "mock-acp",
		Name:       "Mock ACP",
		Binary:     selfBin,
		BinaryPath: selfBin,
		Args:       []string{"-test.run=TestACPHelperProcess"},
		Installed:  true,
	}

	// 1. Verify handshake & AgentInfo extraction
	verified, msg, err := VerifyACPAgent(context.Background(), mockAgent)
	if err != nil {
		t.Fatalf("VerifyACPAgent error: %v", err)
	}
	if verified.AgentName != "Mock ACP Agent" || verified.AgentVersion != "1.0.0" {
		t.Fatalf("unexpected verified agent info: %+v", verified)
	}
	if !strings.Contains(msg, "Mock ACP Agent") {
		t.Errorf("unexpected verify message: %q", msg)
	}

	// 2. Full 3-pass insights.Run over stdio ACP transport
	client := NewACPClient(mockAgent)
	bundle, err := Run(context.Background(), client, RunOptions{
		Comments: []models.Comment{
			{ID: "1", Username: "alice", Text: "Love this build quality!", LikeCount: 30},
		},
		AnonymizeBeforeSend: true,
	})
	if err != nil {
		t.Fatalf("insights.Run via ACP failed: %v", err)
	}
	if bundle.Provider != ProviderACP || !strings.Contains(bundle.Model, "Mock ACP Agent") {
		t.Errorf("unexpected provider/model: %s / %s", bundle.Provider, bundle.Model)
	}
	if bundle.Summary.Dataset.AnalyzedCount != 1 || bundle.Annotations["1"].Emotion != "loved" {
		t.Errorf("unexpected bundle annotations: %+v", bundle)
	}
	if !strings.Contains(bundle.Synthesis.PinnedFAQ, "bio") {
		t.Errorf("expected pinned FAQ from ACP synthesis, got %q", bundle.Synthesis.PinnedFAQ)
	}
}

func TestDiscoverACPAgentsReturnsRegistry(t *testing.T) {
	agents := DiscoverACPAgents()
	if len(agents) < 5 {
		t.Fatalf("expected registry of known ACP agents, got %d", len(agents))
	}
	// Ensure custom command resolution errors cleanly on missing binary
	if _, err := ResolveACPAgent("", "definitely-not-a-real-binary-xyz --acp"); err == nil {
		t.Fatalf("expected error for missing custom ACP binary")
	}
	fmt.Printf("Discovered %d registry entries\n", len(agents))
}
