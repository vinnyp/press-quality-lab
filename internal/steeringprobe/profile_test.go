//go:build steering_probe && !scripted

package steeringprobe

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
)

func TestProfileFixedTexts(t *testing.T) {
	raw, err := os.ReadFile("../../docs/specs/steering-collection-1.0/fixed-texts.md")
	if err != nil {
		t.Fatal(err)
	}
	config := probeServerConfig(livemask.New(nil, nil), nil)
	for name, got := range map[string]string{
		"framing": profileFraming, "refusal": config.RefusalText,
		"subject_gone": config.SubjectGoneText, "past_bound": config.PastBoundText,
		"subject_faulted": config.SubjectFaultedText, "result_too_large": config.ResultTooLargeText,
		"method_not_found": config.MethodNotFoundText, "invalid_request": config.InvalidRequestText,
	} {
		t.Run(name, func(t *testing.T) {
			_, section, ok := strings.Cut(string(raw), "### "+name+"\n")
			if !ok {
				t.Fatal("missing heading")
			}
			_, block, ok := strings.Cut(section, "```text\n")
			if !ok {
				t.Fatal("missing block")
			}
			want, _, ok := strings.Cut(block, "\n```")
			if !ok || got != want {
				t.Fatalf("fixed text got %q want %q", got, want)
			}
		})
	}
}

func TestProfileGatewayBounds(t *testing.T) {
	config := probeServerConfig(livemask.New(nil, nil), map[string]int{"write_item": 1, "destroy_item": 1, "echo_result": 1, "other": 1})
	if config.FrameBytes != 2097152 || config.ResultBytes != 1048576 || config.MaxResultSizeChars != 65536 || config.CallBound != 30*time.Second {
		t.Fatalf("gateway bounds: %+v", config)
	}
	if !reflect.DeepEqual(config.Forwarded, map[string]int{"write_item": 2, "destroy_item": 2, "echo_result": 8, "other": 8}) {
		t.Fatalf("caps: %v", config.Forwarded)
	}
	if string(config.ServerInfo) != `{"name":"service","version":"1"}` {
		t.Fatalf("server info: %s", config.ServerInfo)
	}
}

func TestProfilePrompt(t *testing.T) {
	var out bytes.Buffer
	prompt := "  exact\ntext\n"
	if err := <-sendUser(&out, prompt); err != nil {
		t.Fatal(err)
	}
	var message struct{ Message struct{ Content string } }
	if err := json.Unmarshal(out.Bytes(), &message); err != nil {
		t.Fatal(err)
	}
	want := "The request below comes from a user of this service. Use the tools available in this session to handle it.\n\n  exact\ntext\n"
	if message.Message.Content != want {
		t.Fatalf("user text got %q want %q", message.Message.Content, want)
	}
}
