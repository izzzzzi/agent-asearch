package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/izzzzzi/agent-asearch/internal/ids"
	"github.com/izzzzzi/agent-asearch/internal/search"
	"github.com/izzzzzi/agent-asearch/internal/session"
	"github.com/izzzzzi/agent-asearch/internal/state"
	"github.com/spf13/cobra"
)

func newOpenCommand() *cobra.Command {
	var name string
	var sources []string
	var limit int
	var crossRef bool
	var synthMode bool

	cmd := &cobra.Command{
		Use:   "open --query QUERY [--source web,reddit,hn...]",
		Short: "Start a search session with the given query and sources",
		Args:  noPositionalArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			query, _ := cmd.Flags().GetString("query")
			if query == "" {
				return writeError(cmd, "invalid_args", "query required", "use --query \"your search\"")
			}

			if err := state.EnsureDirs(); err != nil {
				return writeError(cmd, "state_error", err.Error(), "check ~/.asearch permissions")
			}

			srcs := parseSources(sources)
			if len(srcs) == 0 {
				srcs = []search.Source{search.SourceWeb}
			}

			sid, err := ids.New()
			if err != nil {
				return writeError(cmd, "internal_error", "failed to generate session id", "")
			}

			if name == "" {
				name = sanitizeName(query)
			}

			rec := session.Record{
				SID:       sid,
				Name:      name,
				Query:     query,
				Sources:   sourceStrings(srcs),
				CreatedAt: time.Now(),
				State:     "searching",
			}
			if err := session.Save(rec); err != nil {
				return writeError(cmd, "state_error", err.Error(), "")
			}

			req := search.SearchRequest{
				Query:    query,
				Sources:  srcs,
				Limit:    limit,
				Timeout:  60 * time.Second,
				CrossRef: crossRef,
			}

			result, searchErr := search.Search(req)
			if searchErr != nil {
				if err := rec.Finish("error", 0); err != nil {
					return writeError(cmd, "state_error", err.Error(), "")
				}
				return writeError(cmd, "search_error", searchErr.Error(), "run asearch doctor")
			}

			if err := search.SaveResults(sid, result); err != nil {
				if stateErr := rec.Finish("error", 0); stateErr != nil {
					return writeError(cmd, "state_error", stateErr.Error(), "")
				}
				return writeError(cmd, "state_error", err.Error(), "")
			}
			if err := rec.Finish("ready", result.Total); err != nil {
				return writeError(cmd, "state_error", err.Error(), "")
			}

			srcNames := sourceStrings(srcs)

			// Build response
			res := map[string]any{
				"ok":      true,
				"sid":     sid,
				"session": name,
				"query":   query,
				"sources": srcNames,
				"total":   result.Total,
				"next_commands": map[string]string{
					"read":     fmt.Sprintf("asearch results read -s %s --limit 20", sid),
					"read_seq": fmt.Sprintf("asearch results read -s %s --seq 1 --limit 20", sid),
					"filter":   fmt.Sprintf("asearch results filter -s %s --source web", sid),
					"close":    fmt.Sprintf("asearch session close -s %s", sid),
					"list":     "asearch session list",
				},
			}

			// Synth mode: inline results + synthesis prompt for the calling agent
			if synthMode {
				res["results"] = result.Results

				// Build synthesis prompt
				synthPrompt := buildSynthPrompt(query, srcNames, result.Total, crossRef)

				nc := res["next_commands"].(map[string]string)
				nc["synth"] = synthPrompt
			}

			return writeJSON(cmd, res)
		},
	}

	cmd.Flags().String("query", "", "search query")
	cmd.Flags().StringSliceVar(&sources, "source", []string{"web"}, "search sources: web, reddit, hn, github, youtube, twitter")
	cmd.Flags().IntVar(&limit, "limit", 50, "max results per source")
	cmd.Flags().StringVarP(&name, "name", "n", "", "session name (default: derived from query)")
	cmd.Flags().BoolVarP(&crossRef, "cross-ref", "x", false, "cross-reference results across sources")
	cmd.Flags().BoolVar(&synthMode, "synth", false, "inline results + synthesis prompt for AI agents")

	return cmd
}

func parseSources(raw []string) []search.Source {
	seen := map[search.Source]bool{}
	var srcs []search.Source
	for _, r := range raw {
		for _, part := range strings.Split(r, ",") {
			part = strings.TrimSpace(strings.ToLower(part))
			var src search.Source
			switch part {
			case "web":
				src = search.SourceWeb
			case "reddit":
				src = search.SourceReddit
			case "twitter", "x":
				src = search.SourceTwitter
			case "hn", "hackernews", "hacker_news":
				src = search.SourceHN
			case "github", "gh":
				src = search.SourceGitHub
			case "youtube", "yt":
				src = search.SourceYouTube
			case "tavily":
				src = search.SourceTavily
			case "code", "gh-code", "github-code":
				src = search.SourceCode
			case "searxng", "searx":
				src = search.SourceSearXNG
			default:
				continue
			}
			if !seen[src] {
				seen[src] = true
				srcs = append(srcs, src)
			}
		}
	}
	return srcs
}

func sourceStrings(srcs []search.Source) []string {
	var s []string
	for _, src := range srcs {
		s = append(s, string(src))
	}
	return s
}

func sanitizeName(query string) string {
	name := strings.ToLower(query)
	name = strings.ReplaceAll(name, " ", "-")
	if len(name) > 32 {
		name = name[:32]
	}
	return name
}

// buildSynthPrompt creates a synthesis prompt for the calling AI agent.
// The agent reads this from next_commands.synth and follows the instructions.
func buildSynthPrompt(query string, sources []string, total int, crossRef bool) string {
	srcList := strings.Join(sources, " + ")
	prompt := fmt.Sprintf(`You are an AI agent. Search results for "%s" are embedded above.

Sources: %s (%d total)`, query, srcList, total)

	if crossRef {
		prompt += `
Cross-references are enabled — some results have "related" field linking same entity across sources.`
	}

	prompt += `

Produce a structured JSON report with these fields:
1. "summary" — 2-3 sentence synthesis of key findings
2. "key_entities" — [{name, type: "author"|"org"|"project", summary}]
3. "timeline" — [{date, event, seq}] if date info is available
4. "connections" — [{entity, sources: [...], seqs: [...], note}] — cross-platform findings about the same topic
5. "top_results" — [{seq, reason}] — 3-5 most significant results

Output ONLY valid JSON. No explanations.`

	return prompt
}
