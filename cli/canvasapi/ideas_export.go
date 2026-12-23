package canvasapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

const (
	ideaExportDateLayout = "2006-01-02"
	ideaExportTitleWords = 6
)

// ExportIdeasMarkdown writes one Markdown file per sheet into dir and returns
// the file count. Files go into a dated subfolder as <date>-<sheet id>.md and
// never overwrite an existing file. Private ideas are included: the export is
// the user's own backup.
func ExportIdeasMarkdown(ctx context.Context, dir string) (int, error) {
	return exportIdeasMarkdownAt(nonNilContext(ctx), dir, time.Now())
}

func exportIdeasMarkdownAt(ctx context.Context, dir string, now time.Time) (int, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return 0, errors.New("fabrik: export folder is required")
	}
	snapshot, err := canvasstore.ListIdeas(ctx)
	if err != nil {
		return 0, err
	}
	sheets := ideaSheetsFromSnapshot(snapshot.Ideas)
	if len(sheets) == 0 {
		return 0, nil
	}
	titles := ideaExportTitles(snapshot.Ideas)
	date := now.Format(ideaExportDateLayout)
	folder := filepath.Join(dir, "ideas-"+date)
	if err := os.MkdirAll(folder, 0o750); err != nil {
		return 0, err
	}
	written := 0
	for _, sheet := range sheets {
		body := ideas.RenderMarkdown(sheet, titles, snapshot.Links)
		if body == "" {
			continue
		}
		if err := writeIdeaExportFile(folder, date, sheet.ID, body); err != nil {
			return written, err
		}
		written++
	}
	return written, nil
}

// ideaSheetsFromSnapshot groups live ideas into sheets in reading order.
func ideaSheetsFromSnapshot(all []ideas.Idea) []ideas.Sheet {
	bySheet := map[string][]ideas.Idea{}
	for _, idea := range all {
		bySheet[idea.SheetID] = append(bySheet[idea.SheetID], idea)
	}
	ids := make([]string, 0, len(bySheet))
	for id := range bySheet {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	sheets := make([]ideas.Sheet, 0, len(ids))
	for _, id := range ids {
		items := bySheet[id]
		sort.SliceStable(items, func(i, j int) bool {
			if items[i].Position != items[j].Position {
				return items[i].Position < items[j].Position
			}
			return items[i].ID < items[j].ID
		})
		sheets = append(sheets, ideas.Sheet{ID: id, Ideas: items})
	}
	return sheets
}

// ideaExportTitles maps every idea to its label or first words, so connections
// across sheets still name the other idea.
func ideaExportTitles(all []ideas.Idea) map[string]string {
	titles := make(map[string]string, len(all))
	for _, idea := range all {
		title := strings.TrimSpace(idea.Label)
		if title == "" {
			title = ideaBodyTitle(idea.Body)
		}
		if title != "" {
			titles[idea.ID] = title
		}
	}
	return titles
}

func ideaBodyTitle(body string) string {
	words := strings.Fields(body)
	if len(words) > ideaExportTitleWords {
		words = words[:ideaExportTitleWords]
	}
	return strings.Join(words, " ")
}

// ideaExportFileName builds a file-system safe name from date and sheet id.
func ideaExportFileName(date, sheetID string) string {
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		case r == '-', r == '_':
			return r
		default:
			return '-'
		}
	}, strings.TrimSpace(sheetID))
	if safe == "" {
		safe = "sheet"
	}
	return date + "-" + safe + ".md"
}

// writeIdeaExportFile creates a new file and bumps the suffix on a name clash
// so an earlier export or a foreign file is never overwritten.
func writeIdeaExportFile(folder, date, sheetID, body string) error {
	base := ideaExportFileName(date, sheetID)
	for attempt := 1; attempt <= 1000; attempt++ {
		name := base
		if attempt > 1 {
			name = strings.TrimSuffix(base, ".md") + "-" + strconv.Itoa(attempt) + ".md"
		}
		path := filepath.Join(folder, name)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // G304: path is a sanitized file name inside the chosen export folder.
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		writeErr := writeAndClose(f, body)
		if writeErr != nil {
			return writeErr
		}
		return nil
	}
	return fmt.Errorf("fabrik: no free export file name for sheet %s", sheetID)
}

func writeAndClose(f *os.File, body string) error {
	_, writeErr := f.WriteString(body)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}
