package ipf

import "strings"

// Search finds a phrase in topic titles and article text, in book order.
// It never decodes pictures or follows a link. The second result is false
// if a broken topic or the total expansion budget prevented a full scan.
func (b *Book) Search(query string) ([]int, bool) {
    const (
        maxSearchText  = 16 << 20 // Limit the decoded text inspected per search to 16 MiB.
        maxSearchSpans = 1 << 20  // Also bound repeated cells with little or no text.
    )

    phrase := normalized(query)

    if phrase == "" {
        return nil, true
    }

    complete := true
    remainingText, remainingSpans := maxSearchText, maxSearchSpans

    var matches []int

    for i, topic := range b.Topics {
        if topic.noSearch {
            continue
        }

        if strings.Contains(normalized(topic.Title), phrase) {
            matches = append(matches, i)

            continue
        }

        if remainingText <= 0 || remainingSpans <= 0 {
            complete = false

            continue
        }

        spans, err := b.Article(i)

        if err != nil {
            complete = false

            continue
        }

        remainingSpans -= len(spans)

        var text strings.Builder

        for _, part := range spans {
            if part.Space || part.Picture != 0 {
                text.WriteByte(' ')
            }

            text.WriteString(part.Text)
        }

        remainingText -= text.Len()

        if strings.Contains(normalized(text.String()), phrase) {
            matches = append(matches, i)
        }
    }

    return matches, complete
}

// normalized folds case and whitespace while preserving IPF punctuation.
func normalized(text string) string {
    return strings.ToLower(strings.Join(strings.Fields(text), " "))
}
