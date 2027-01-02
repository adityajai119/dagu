// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package agentcli

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKimiHarnessRun(t *testing.T) {
	t.Parallel()
	requireHarnessRun(t, "kimi", map[string]any{"model": "k2"},
		"kimi", []string{"-p", "--stdin", "--model", "k2"}, "hello\n\ncontext")
}

// The stream of Kimi Code 2.11.0 for a run with one call.
const (
	kimiStart = `{"role":"meta","type":"system.version","version":"2.11.0"}` + "\n"
	kimiCall  = `{"role":"assistant","content":"Let me look first.","tool_calls":[{"type":"function","id":"call_1","function":{"name":"Bash","arguments":"{\"command\":\"echo hi\",\"description\":\"run it\"}"}}]}` + "\n" +
		`{"role":"tool","tool_call_id":"call_1","content":"hi\n"}` + "\n"
	kimiReply = `{"role":"assistant","content":"Done:\n\n  - \"OK\"  \n\tnext"}` + "\n"
	kimiEnd   = `{"role":"meta","type":"session.resume_hint","session_id":"s","command":"kimi -r s","content":"To resume this session: kimi -r s"}` + "\n"
)

// agent.run asks for the events too, and reads the reply from them. A step that
// chooses the format gets what the CLI then writes.
func TestKimiAgent(t *testing.T) {
	t.Parallel()
	agent := Resolve("kimi", nil).Agent()
	require.NotNil(t, agent)
	const prompt = "--help\n@notes.md"
	const stream = kimiStart + kimiCall + kimiReply + kimiEnd
	for name, tc := range map[string]struct {
		args, want []string
		text       string
	}{
		"Reply": {nil, []string{"--output-format", "stream-json", "-p", "--stdin"}, "Done:\n\n  - \"OK\"  \n\tnext"},
		// Its short options do not choose the format.
		"ShortOption": {[]string{"-m", "k2"}, []string{"--output-format", "stream-json", "-p", "--stdin", "-m", "k2"}, "Done:\n\n  - \"OK\"  \n\tnext"},
		"OwnFormat":   {[]string{"--output-format=stream-json"}, []string{"-p", "--stdin", "--output-format=stream-json"}, strings.TrimSuffix(stream, "\n")},
	} {
		t.Run(name, func(t *testing.T) {
			in := Input{Prompt: prompt, Args: tc.args}
			cmd, err := agent.Command(in)
			require.NoError(t, err)
			assert.Equal(t, tc.want, cmd.Args)
			assert.Equal(t, prompt, string(cmd.Stdin))
			transcript, err := agent.Parse(in, strings.NewReader(stream), 0)
			require.NoError(t, err)
			assert.Equal(t, tc.text, transcript.Text)
		})
	}
}

// The text of a CLI with events is limited while it is collected.
func TestTextAgentLimit(t *testing.T) {
	t.Parallel()
	chunk, written := make([]byte, 1<<20), 0
	agent := TextAgent{Live: &Live{Required: true, Text: func(_ io.Reader, w io.Writer) error {
		for range maxTextResult/len(chunk) + 1 {
			n, err := w.Write(chunk)
			if err != nil {
				return err
			}
			written += n
		}
		return nil
	}}}
	_, err := agent.Parse(Input{}, strings.NewReader(""), 0)
	assert.ErrorContains(t, err, "the CLI wrote more than 67108864 bytes to stdout")
	assert.Equal(t, maxTextResult, written)
}

// kimiGoalCall is a message that completes a goal, with the field content, and
// the lines after it.
func kimiGoalCall(content string) string {
	return `{"role":"assistant",` + content + `"tool_calls":[{"type":"function","id":"call_2","function":{"name":"UpdateGoal","arguments":"{\"status\":\"complete\"}"}}]}` + "\n" +
		`{"role":"tool","tool_call_id":"call_2","content":"Goal completed successfully."}` + "\n" +
		`{"type":"goal.summary","status":"complete"}` + "\n"
}

func TestKimiText(t *testing.T) {
	t.Parallel()
	const reply = "Done:\n\n  - \"OK\"  \n\tnext\n"
	for name, tc := range map[string]struct{ stdout, want string }{
		"Reply": {kimiStart + kimiCall + kimiReply + kimiEnd, reply},
		// A task in the background ends after the first reply.
		"LastReply": {kimiStart + kimiReply + `{"role":"assistant","content":"The build is done.\n"}` + "\n" + kimiEnd, "The build is done.\n"},
		"Goal":      {kimiStart + kimiReply + `{"type":"goal.summary","content":"Goal complete"}` + "\n" + kimiEnd, reply},
		// At its step limit, a goal can end with a call and no message after it.
		"OnlyCall":     {kimiStart + kimiCall + kimiGoalCall("") + kimiEnd, ""},
		"TextWithCall": {kimiStart + kimiCall + kimiGoalCall(`"content":"Done.",`) + kimiEnd, "Done.\n"},
		"Failed":       {kimiStart, ""},
		"Killed":       {kimiStart + kimiReply + `{"role":"assistant","con`, "{\"role\":\"assistant\",\"con\n" + reply},
		// The CLI tells this on stdout alone.
		"Error": {`{"type":"error","code":"session.held","message":"held"}` + "\n", `{"type":"error","code":"session.held","message":"held"}` + "\n"},
	} {
		var out bytes.Buffer
		require.NoError(t, kimiText(strings.NewReader(tc.stdout), &out), name)
		assert.Equal(t, tc.want, out.String(), name)
	}

	// A lost line can be the reply, so no message before it is.
	lost := strings.Repeat("a", maxStreamLine+1) + "\n"
	assert.ErrorContains(t, kimiText(strings.NewReader(kimiStart+kimiCall+lost+kimiEnd), io.Discard), "over the limit of 64 MiB")
	var out bytes.Buffer
	require.NoError(t, kimiText(strings.NewReader(kimiStart+kimiCall+lost+kimiReply+kimiEnd), &out))
	assert.Equal(t, reply, out.String())
}

func TestKimiActivities(t *testing.T) {
	t.Parallel()
	read := kimiActivities()
	for _, tc := range []struct {
		name, lines string
		want        []Activity
	}{
		{"Start", kimiStart, nil},
		{"Call", kimiCall, []Activity{
			{Kind: ActivityMessage, Text: "Let me look first."},
			{Kind: ActivityCall, Tool: "Bash", Text: "echo hi"},
		}},
		{"OtherCalls", `{"role":"assistant","tool_calls":[{"function":{"name":"Read","arguments":"{\"path\":\"a.go\"}"}},{"function":{"name":"mcp__github__get_issue","arguments":"{\"n\":1}"}}]}`, []Activity{
			{Kind: ActivityCall, Tool: "Read", Text: "a.go"},
			{Kind: ActivityCall, Tool: "github/get_issue", Text: `{"n":1}`},
		}},
		{"Retry", `{"role":"meta","type":"turn.step.retrying","failed_attempt":1,"next_attempt":2,"max_attempts":10,"delay_ms":512.3,"error_name":"APIStatusError","error_message":"overloaded","status_code":503}`,
			[]Activity{{Kind: ActivityNotice, Text: "Model request failed (503 overloaded): retry 1 of 9 in 500ms"}}},
		{"Plain", "Loading", nil},
		{"Reply", kimiReply, []Activity{{Kind: ActivityMessage, Text: "Done:\n\n  - \"OK\"  \n\tnext"}}},
		{"End", kimiEnd, []Activity{{Kind: ActivityReply, Text: "Done:\n\n  - \"OK\"  \n\tnext"}}},
		{"EndWithCall", kimiGoalCall("") + kimiEnd, []Activity{{Kind: ActivityCall, Tool: "UpdateGoal", Text: `{"status":"complete"}`}, {Kind: ActivityReply}}},
	} {
		var got []Activity
		for line := range strings.Lines(tc.lines) {
			got = append(got, read([]byte(strings.TrimSuffix(line, "\n")))...)
		}
		assert.Equal(t, tc.want, got, tc.name)
	}
}
