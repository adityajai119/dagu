// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package agentcli

import "github.com/dagucloud/dagu/v3/internal/ir"

// The provider kimi runs Kimi Code. With -p it runs each tool that its
// configuration does not deny without asking, and refuses its permission
// options, so it has no Sandbox.
func init() {
	define(CLI{
		Name: "kimi",
		Harness: Invocation{
			Binary:     "kimi",
			PrefixArgs: []string{"-p", "--stdin"},
			Prompt:     Prompt{Mode: ir.HarnessPromptModeStdin},
		},
		SkillAgent: &SkillAgent{ID: "kimi-code-cli"},
		Live: &Live{
			Args:       []string{"--output-format", "stream-json"},
			Format:     Refusal{"outputformat"},
			Activities: kimiActivities,
			Text:       kimiText,
			// The text format writes every message of the agent, each with a
			// bullet and its other lines indented.
			Required: true,
		},
	})
}
