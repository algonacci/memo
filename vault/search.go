package vault

import (
	"context"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Fuzzy scores how well query matches s as a subsequence, case-insensitive:
// higher is better, and ok is false when it does not match. Matches at the
// start of words and runs of consecutive letters score higher.
func Fuzzy(query, s string) (score int, ok bool) {
	q := []rune(strings.ToLower(strings.TrimSpace(query)))
	if len(q) == 0 {
		return 0, true
	}
	if strings.Contains(strings.ToLower(s), string(q)) {
		score += 100
	}
	prev, run, qi := ' ', 0, 0
	for _, r := range s {
		lr := unicode.ToLower(r)
		if qi < len(q) && lr == q[qi] {
			qi++
			run++
			score += 1 + run
			if !unicode.IsLetter(prev) && !unicode.IsDigit(prev) {
				score += 8
			}
		} else {
			run = 0
		}
		prev = r
	}
	if qi < len(q) {
		return 0, false
	}
	return score - utf8.RuneCountInString(s)/8, true
}

// Hit is a line of a note matching a search.
type Hit struct {
	Path string
	Line int // from 0
	Text string
}

// Doc is a note's text to search, taken from the index on the UI thread;
// strings are immutable, so a goroutine may search them.
type Doc struct{ Path, Text string }

// Search finds lines containing every word of query, case-insensitive,
// at most limit hits. File names match too, as line -1.
func Search(ctx context.Context, docs []Doc, query string, limit int) []Hit {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return nil
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].Path < docs[j].Path })
	var hits []Hit
	for i, d := range docs {
		if i%64 == 0 && ctx.Err() != nil {
			return hits
		}
		if containsAll(strings.ToLower(d.Path), words) {
			hits = append(hits, Hit{Path: d.Path, Line: -1, Text: noteName(d.Path)})
		}
		if !containsAll(strings.ToLower(d.Text), words[:1]) {
			continue
		}
		for n, line := range strings.Split(d.Text, "\n") {
			if containsAll(strings.ToLower(line), words) {
				hits = append(hits, Hit{Path: d.Path, Line: n, Text: strings.TrimSpace(strings.TrimRight(line, "\r"))})
				if len(hits) >= limit {
					return hits
				}
			}
		}
	}
	return hits
}

func containsAll(s string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(s, w) {
			return false
		}
	}
	return true
}
