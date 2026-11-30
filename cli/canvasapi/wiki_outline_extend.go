package canvasapi

import (
	"encoding/json"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/wiki"
)

// buildWikiOutlineExtendPrompt asks the planner for NEW pages only, covering subsystems no page cites yet.
func buildWikiOutlineExtendPrompt(req wiki.OutlinePlanRequest) string {
	type existingDigest struct {
		Slug   string `json:"slug"`
		Title  string `json:"title"`
		Parent string `json:"parent_slug"`
	}
	type uncoveredDigest struct {
		ID        string   `json:"id"`
		Title     string   `json:"title"`
		Files     []string `json:"files"`
		FileCount int      `json:"file_count"`
	}
	existing := make([]existingDigest, 0, len(req.Existing))
	for _, p := range req.Existing {
		existing = append(existing, existingDigest{Slug: p.Slug, Title: p.Title, Parent: p.ParentSlug})
	}
	uncovered := make([]uncoveredDigest, 0, len(req.Uncovered))
	for _, s := range req.Uncovered {
		uncovered = append(uncovered, uncoveredDigest{
			ID: s.ID, Title: s.Title, FileCount: len(s.Files), Files: firstStrings(s.Files, 8),
		})
	}
	exJSON, exErr := json.MarshalIndent(existing, "", "  ")
	if exErr != nil {
		exJSON = []byte("[]")
	}
	unJSON, unErr := json.MarshalIndent(uncovered, "", "  ")
	if unErr != nil {
		unJSON = []byte("[]")
	}

	var b strings.Builder
	b.WriteString("You are extending the code wiki for `" + req.RepoName + "`. " +
		"The wiki already has an outline; some code is not covered by any page yet.\n")
	if req.RepairHint != "" {
		b.WriteString("Your previous answer was rejected: " + req.RepairHint + ". Return corrected JSON.\n")
	}
	b.WriteString("Return ONLY valid JSON matching this schema. `kind` is one of section|subsystem|topic.\n")
	b.WriteString("```json\n{\n  \"repo_summary\": \"\",\n  \"pages\": [\n")
	b.WriteString("    {\"slug\": \"new-topic\", \"parent_slug\": \"\", \"title\": \"New Topic\", " +
		"\"kind\": \"section\", \"summary\": \"...\", \"source_files\": [\"path/from/uncovered.go\"], " +
		"\"focus_questions\": [\"...\"]}\n")
	b.WriteString("  ]\n}\n```\n")
	b.WriteString("Rules:\n")
	b.WriteString("1. Return NEW pages only: 1–6 pages covering the uncovered subsystems below. " +
		"Do not return existing pages.\n")
	b.WriteString("2. Never change, rename or repeat an existing slug or title.\n")
	b.WriteString("3. Set `parent_slug` to an existing slug from the list below, or \"\" for a top-level page. " +
		"A new page may also be the parent of another new page.\n")
	b.WriteString("4. Titles are 1–5 words, specific, and unique across the whole wiki.\n")
	b.WriteString("5. Every page lists 3–15 real `source_files` taken from the uncovered subsystems " +
		"(or other verified files); never invent paths.\n")
	b.WriteString("6. `summary` = one sentence on what the reader learns. Output JSON only.\n\n")
	b.WriteString("## Existing pages (do not change)\n```json\n" + string(exJSON) + "\n```\n\n")
	b.WriteString("## Uncovered subsystems\n```json\n" + string(unJSON) + "\n```\n")
	return b.String()
}
