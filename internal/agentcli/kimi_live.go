// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package agentcli

import (
	"encoding/json"
	"io"
)

// kimiDetailKeys are the fields of the arguments of a built-in tool that tell
// what a call does.
var kimiDetailKeys = []string{"command", "pattern", "url", "skill", "path", "description"}

// kimiEvent is the part of a line of --output-format stream-json that Dagu
// reads. The stream holds the messages of the agent and the results of its
// calls, but not whether a call failed, nor the work of a subagent.
type kimiEvent struct {
	// Role is assistant, tool or meta. The summary of a goal has none.
	Role string `json:"role"`
	// Type is that of a line without a message.
	Type string `json:"type"`
	// Content is the text of a message, or "" for one that only calls tools.
	Content   string `json:"content"`
	ToolCalls []struct {
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	} `json:"tool_calls"`
	// The others are those of a model request that the CLI sends again.
	FailedAttempt int     `json:"failed_attempt"`
	MaxAttempts   int     `json:"max_attempts"`
	DelayMS       float64 `json:"delay_ms"`
	ErrorMessage  string  `json:"error_message"`
	StatusCode    int     `json:"status_code"`
}

// parseKimiEvent reads one line of the stream. It reports false for a line that
// is no event, such as the error of a session that another process holds.
func parseKimiEvent(line []byte) (*kimiEvent, bool) {
	var event kimiEvent
	if json.Unmarshal(line, &event) != nil || event.Role == "" && event.Type != "goal.summary" {
		return nil, false
	}
	return &event, true
}

// kimiActivities is the Activities of kimi.
func kimiActivities() func(line []byte) []Activity {
	// The text of the latest message of the agent, which is its reply once the
	// CLI tells how to resume the session.
	reply := ""
	return func(line []byte) []Activity {
		event, ok := parseKimiEvent(line)
		if !ok {
			return nil
		}
		switch event.Type {
		case "turn.step.retrying":
			return []Activity{{Kind: ActivityNotice, Text: retryNotice(event.StatusCode, event.ErrorMessage, event.FailedAttempt, event.MaxAttempts-1, event.DelayMS)}}
		case "session.resume_hint":
			return []Activity{{Kind: ActivityReply, Text: reply}}
		}
		if event.Role != "assistant" {
			return nil
		}
		reply = event.Content
		var activities []Activity
		if reply != "" {
			activities = append(activities, Activity{Kind: ActivityMessage, Text: reply})
		}
		for _, call := range event.ToolCalls {
			name, arguments := call.Function.Name, json.RawMessage(call.Function.Arguments)
			activities = append(activities, Activity{Kind: ActivityCall, Tool: toolLabel(name), Text: callDetail(name, arguments, kimiDetailKeys, "")})
		}
		return activities
	}
}

// kimiText is the Text of kimi: the text of the last message of the agent. When
// that message only calls tools, or its line can be lost, the run has no reply,
// since an earlier message tells progress.
func kimiText(stdout io.Reader, w io.Writer) error {
	reply := ""
	return writeReply(stdout, w, func(line []byte) bool {
		event, ok := parseKimiEvent(line)
		if !ok {
			return false
		}
		if event.Role == "assistant" {
			reply = event.Content
		}
		return true
	}, func() { reply = "" }, func() (string, bool) { return reply, reply != "" })
}
