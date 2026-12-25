package ideas

import (
	"strings"
)

const markdownTitleWords = 6

// RenderMarkdown renders one sheet for the Markdown export: each idea as a
// paragraph, followed by its tags and its connections with reasons.
func RenderMarkdown(sheet Sheet, titles map[string]string, links []Link) string {
	if len(sheet.Ideas) == 0 {
		return ""
	}
	knownTitles := sheetTitles(sheet, titles)
	var b strings.Builder
	b.WriteString("# Ideas\n")
	for _, idea := range sheet.Ideas {
		writeIdeaMarkdown(&b, idea, knownTitles, links)
	}
	return b.String()
}

func sheetTitles(sheet Sheet, titles map[string]string) map[string]string {
	out := make(map[string]string, len(titles)+len(sheet.Ideas))
	for id, title := range titles {
		out[id] = title
	}
	for _, idea := range sheet.Ideas {
		if strings.TrimSpace(out[idea.ID]) != "" {
			continue
		}
		out[idea.ID] = fallbackTitle(idea.Body)
	}
	return out
}

func fallbackTitle(body string) string {
	words := strings.Fields(body)
	if len(words) > markdownTitleWords {
		words = words[:markdownTitleWords]
	}
	return strings.Join(words, " ")
}

func writeIdeaMarkdown(b *strings.Builder, idea Idea, titles map[string]string, links []Link) {
	b.WriteString("\n## ")
	b.WriteString(titleOrID(titles, idea.ID))
	b.WriteString("\n\n")
	b.WriteString(idea.Body)
	b.WriteString("\n")
	writeTagsMarkdown(b, idea.Tags)
	writeConnectionsMarkdown(b, idea.ID, titles, links)
}

func titleOrID(titles map[string]string, id string) string {
	if title := strings.TrimSpace(titles[id]); title != "" {
		return title
	}
	return id
}

func writeTagsMarkdown(b *strings.Builder, tags []Tag) {
	names := make([]string, 0, len(tags))
	for _, tag := range tags {
		name := NormalizeTag(tag.Name)
		if name != "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return
	}
	b.WriteString("\nTags: ")
	b.WriteString(strings.Join(names, ", "))
	b.WriteString("\n")
}

func writeConnectionsMarkdown(b *strings.Builder, ideaID string, titles map[string]string, links []Link) {
	lines := make([]string, 0)
	for _, link := range links {
		other := otherEnd(link, ideaID)
		if link.State == LinkRejected || other == "" {
			continue
		}
		lines = append(lines, connectionLine(link, titleOrID(titles, other)))
	}
	if len(lines) == 0 {
		return
	}
	b.WriteString("\nConnections:\n")
	for _, line := range lines {
		b.WriteString("- ")
		b.WriteString(line)
		b.WriteString("\n")
	}
}

func otherEnd(link Link, ideaID string) string {
	if link.AID == ideaID && link.BID != ideaID {
		return link.BID
	}
	if link.BID == ideaID && link.AID != ideaID {
		return link.AID
	}
	return ""
}

func connectionLine(link Link, otherTitle string) string {
	line := relationWords(link.Relation) + ": " + otherTitle
	if reason := strings.TrimSpace(link.Reason); reason != "" {
		line += " — " + reason
	}
	return line
}

func relationWords(relation Relation) string {
	switch relation {
	case RelationBuildsOn:
		return "builds on"
	case RelationSameProblem:
		return "same problem"
	case RelationContradicts:
		return "contradicts"
	default:
		return "connected"
	}
}
