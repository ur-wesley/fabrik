package usage

import (
	"fmt"
	"io"
)

func PrintSummaryText(w io.Writer, s Summary) error {
	_, err := fmt.Fprintf(w, "questions %d errors %d groups %d\n", s.QuestionCount, s.ErrorCount, len(s.ByKindName))
	return err
}
