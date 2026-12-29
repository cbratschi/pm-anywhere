package ipf

import "strings"

// Search finds a phrase in topic titles and article text, in book order.
// It never decodes pictures or follows a link. The second result is false
// if a broken topic or the total expansion budget prevented a full scan.
func (b *Book) Search(query string) ([]int, bool) {
    phrase := normalized(query)

    if phrase == "" {
        return nil, true
    }

    return b.search(func(text string) bool {
        return strings.Contains(normalized(text), phrase)
    }, true)
}

// SearchSections implements the IPF All sections scope. It presents each
// searchable body to match in book order, excluding heading text. The
// second result reports whether the bounded scan reached every section.
func (b *Book) SearchSections(match func(string) bool) ([]int, bool) {
    return b.search(match, false)
}

// search bounds the text extracted for a single query. A title match can
// avoid decoding the body when headings participate in the search.
func (b *Book) search(match func(string) bool, headings bool) ([]int, bool) {
    const (
        maxSearchText  = 16 << 20 // Limit the decoded text inspected per search to 16 MiB.
        maxSearchSpans = 1 << 20  // Also bound repeated cells with little or no text.
    )

    complete := true
    remainingText, remainingSpans := maxSearchText, maxSearchSpans

    var matches []int

    for i, topic := range b.Topics {
        if topic.noSearch {
            continue
        }

        if headings && match(topic.Title) {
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

        if match(text.String()) {
            matches = append(matches, i)
        }
    }

    return matches, complete
}

// normalized folds case and whitespace while preserving IPF punctuation.
func normalized(text string) string {
    return strings.ToLower(strings.Join(strings.Fields(text), " "))
}
