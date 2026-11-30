package vault

import (
	"path"
	"sort"
	"strings"
)

// Rewrite is a note whose links a move changes: its path before the move
// and its text after.
type Rewrite struct {
	Path    string // where the note is before the move
	OldHash Hash   // the content the rewrite was computed from
	Text    string
}

// PlanMove computes the link updates for moving files: moves maps old
// vault paths to new ones (a folder move lists every file in it). Every
// link keeps leading to the file it led to before: a link whose text no
// longer resolves there after the move (it named a moved file, or the
// move changed which of several same-named files wins) gets the shortest
// text that does, the file name, else its path. #heading, ^block, |alias
// and every other byte stay as they were (MEMO-007).
func (ix *Index) PlanMove(moves map[string]string) []Rewrite {
	post := NewIndex()
	for p, n := range ix.Notes {
		np := movedPath(moves, p)
		post.Notes[np] = &Note{Path: np, Name: noteName(np), Parsed: n.Parsed}
	}
	for p := range ix.Images {
		post.Images[movedPath(moves, p)] = true
	}
	post.Relink()
	var out []Rewrite
	for _, p := range ix.NotePaths() {
		n := ix.Notes[p]
		np := movedPath(moves, p)
		type edit struct {
			start, end int
			text       string
		}
		var edits []edit
		for _, l := range n.Parsed.Links {
			if l.Target == "" {
				continue
			}
			r := ix.Resolve(l.Target, p)
			if !r.OK {
				continue
			}
			want := movedPath(moves, r.Path)
			if pr := post.Resolve(l.Target, np); pr.OK && pr.Path == want {
				continue
			}
			for _, cand := range targetForms(l.Target, want) {
				if pr := post.Resolve(cand, np); pr.OK && pr.Path == want {
					edits = append(edits, edit{l.TStart, l.TEnd, cand})
					break
				}
			}
		}
		if len(edits) == 0 {
			continue
		}
		sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
		text := n.Text
		for _, e := range edits {
			text = text[:e.start] + e.text + text[e.end:]
		}
		out = append(out, Rewrite{Path: p, OldHash: n.Hash, Text: text})
	}
	return out
}

// targetForms lists link texts naming file p, in the order to try: the
// form the old text had (name or path, with or without .md) first.
func targetForms(old, p string) []string {
	name, full := path.Base(p), p
	if IsNote(p) && !IsNote(old) {
		name, full = noteName(p), strings.TrimSuffix(p, path.Ext(p))
	}
	if strings.Contains(strings.ReplaceAll(old, `\`, "/"), "/") {
		return []string{full, name, p}
	}
	return []string{name, full, p}
}

// Moves lists the files a move of from (a file or a folder) to `to`
// takes along.
func (ix *Index) Moves(from, to string) map[string]string {
	moves := map[string]string{}
	if ix.Notes[from] != nil || ix.Images[from] {
		moves[from] = to
		return moves
	}
	prefix := from + "/"
	for p := range ix.Notes {
		if strings.HasPrefix(p, prefix) {
			moves[p] = to + "/" + p[len(prefix):]
		}
	}
	for p := range ix.Images {
		if strings.HasPrefix(p, prefix) {
			moves[p] = to + "/" + p[len(prefix):]
		}
	}
	return moves
}

// MoveResult says what a move changed.
type MoveResult struct {
	Updated []string // notes whose links were updated, at their new paths
	Skipped []string // notes changed on disk since indexed, left alone
}

// MoveWithLinks moves a file or folder and updates the links to what it
// moved. A note whose file no longer matches the index is not rewritten
// (MEMO-005); the caller reindexes and reports it.
func (v *Vault) MoveWithLinks(ix *Index, from, to string) (MoveResult, error) {
	var res MoveResult
	moves := ix.Moves(from, to)
	plan := ix.PlanMove(moves)
	ready := plan[:0]
	boms := map[string]bool{}
	for _, rw := range plan {
		b, err := v.Read(rw.Path)
		if err != nil || HashOf(b) != rw.OldHash {
			res.Skipped = append(res.Skipped, rw.Path)
			continue
		}
		_, boms[rw.Path] = SplitBOM(b)
		ready = append(ready, rw)
	}
	if err := v.Move(from, to); err != nil {
		return res, err
	}
	for _, rw := range ready {
		dst := movedPath(moves, rw.Path)
		if err := v.Write(dst, JoinBOM([]byte(rw.Text), boms[rw.Path])); err != nil {
			return res, err
		}
		res.Updated = append(res.Updated, dst)
	}
	return res, nil
}

func movedPath(moves map[string]string, p string) string {
	if np, ok := moves[p]; ok {
		return np
	}
	return p
}
