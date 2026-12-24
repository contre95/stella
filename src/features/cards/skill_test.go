package cards

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/contre95/stella/src/features/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPGroupSkill(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestCards(t)
	cs := newTestSessionFor(t, svc)

	g, err := svc.AddGroup(ctx, auth.LocalUserID, "Japanese")
	if err != nil {
		t.Fatal(err)
	}
	grouped, err := svc.AddDeck(ctx, auth.LocalUserID, "Verbs", "", "", g.ID)
	if err != nil {
		t.Fatal(err)
	}
	loose, err := svc.AddDeck(ctx, auth.LocalUserID, "Loose", "", "", "")
	if err != nil {
		t.Fatal(err)
	}

	call := func(name string, args map[string]any) (GroupSkillOutput, bool) {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcpsdk.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		var out GroupSkillOutput
		if res.IsError {
			return out, false
		}
		raw, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out, true
	}

	if _, ok := call("set_group_skill", map[string]any{"groupId": g.ID, "skill": "Use furigana.\r\n"}); !ok {
		t.Fatal("set_group_skill failed")
	}
	// Renaming must not wipe the skill.
	if _, err := svc.UpdateGroup(ctx, auth.LocalUserID, g.ID, "Nihongo"); err != nil {
		t.Fatal(err)
	}
	if out, _ := call("get_group_skill", map[string]any{"deckId": grouped.ID}); out.Skill != "Use furigana." || out.Name != "Nihongo" {
		t.Fatalf("by deck: %+v", out)
	}
	if out, ok := call("get_group_skill", map[string]any{"deckId": loose.ID}); !ok || out.Skill != "" {
		t.Fatalf("ungrouped deck: %+v ok=%v", out, ok)
	}
	if _, ok := call("set_group_skill", map[string]any{"groupId": g.ID, "skill": strings.Repeat("a", MaxSkillLength+1)}); ok {
		t.Fatal("oversized skill accepted")
	}
	if _, ok := call("get_group_skill", map[string]any{}); ok {
		t.Fatal("missing ids accepted")
	}
}
