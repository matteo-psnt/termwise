package gallery

// One conversation, shown in every look: a question, some reasoning, two
// tool calls and an answer with a code block.

const (
	fxCwd    = "~/Projects/storefront"
	fxBranch = "main"
	fxModel  = "Haiku 5.5"
	fxEffort = "high"
	fxTokens = "5.2k"

	fxUser   = "why is the deploy failing on CI?"
	fxQueued = "then check the staging job too"

	fxThinkTitle = "Checking the deploy script"
	fxThinking   = "The error mentions the region, so I'll read scripts/deploy.sh to see which variable it expects, then compare that with what the workflow sets."

	fxAnswer = "The script passes `$AWS_REGION`, but the workflow only sets `AWS_DEFAULT_REGION`, so with `set -u` the script exits before it syncs.\n\nSet it in `deploy.yml`, or fall back in the script:\n\n```bash\nregion=\"${AWS_REGION:-$AWS_DEFAULT_REGION}\"\n```"
)

type fxTool struct {
	name, verb, arg string // bash, Ran, cat scripts/deploy.sh
	summary         string // one-line outcome
	out             []string
	more            int // lines not shown
}

var fxTools = []fxTool{
	{
		name: "read", verb: "Read", arg: "scripts/deploy.sh", summary: "37 lines",
		out:  []string{"#!/usr/bin/env bash", "set -euo pipefail", `aws s3 sync dist/ "s3://$BUCKET" --region "$AWS_REGION"`},
		more: 34,
	},
	{
		name: "grep", verb: "Searched", arg: "AWS_ in .github/workflows", summary: "2 matches",
		out: []string{"deploy.yml:14  AWS_DEFAULT_REGION: us-east-1", "deploy.yml:15  BUCKET: storefront-prod"},
	},
}
