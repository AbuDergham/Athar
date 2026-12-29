package launch

import (
	"errors"
	"strings"
	"testing"

	"github.com/AbuDergham/Athar/internal/adapters"
)

func TestBuildNewSessionWithPrompt(t *testing.T) {
	caps := adapters.Caps{Resume: []string{"claude", "--resume", "{id}"}, NewSession: []string{"claude", "{prompt}"}, RootEnv: "CLAUDE_CONFIG_DIR"}
	prompt := `Read the file C:\Temp\athar\context\conversation-1.md . Continue from where it ended.`
	c, err := Build(Target{Agent: "claude", Title: "Latency probe", Cwd: `C:\work`, Prompt: prompt}, caps, ActionNew, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Args) != 1 || c.Args[0] != prompt {
		t.Fatalf("args %q", c.Args)
	}
	if !strings.Contains(c.CmdLine, `"`+prompt+`"`) {
		t.Fatalf("prompt not quoted as one argument: %s", c.CmdLine)
	}
	// Unsafe prompts and agents without NewSession are refused.
	if _, err := Build(Target{Agent: "claude", Cwd: `C:\work`, Prompt: `x" & calc & "`}, caps, ActionNew, false, nil); !errors.Is(err, ErrUnsafe) {
		t.Fatalf("unsafe prompt: %v", err)
	}
	if _, err := Build(Target{Agent: "x", Prompt: "hi"}, adapters.Caps{Resume: []string{"x", "{id}"}}, ActionNew, false, nil); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("no NewSession: %v", err)
	}
}
