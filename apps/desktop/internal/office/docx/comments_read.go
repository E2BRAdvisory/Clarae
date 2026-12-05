package docx

// The comment anchors of the body, as the reader meets them: the elements w:commentRangeStart,
// w:commentRangeEnd and the run with w:commentReference become sentinel nodes that
// resolveComments turns into the mark "comment" on what the range covers, or into a comment_anchor
// node for a comment that covers nothing.

const (
	sentCommentStart = "\x00cstart"
	sentCommentEnd   = "\x00cend"
	sentCommentRef   = "\x00cref"
)

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (r *reader) commentBoundary(start bool, id string) {
	if id == "" {
		return
	}
	if start {
		if r.cStarted == nil {
			r.cStarted = map[string]bool{}
		}
		r.cStarted[id] = true
		for _, o := range r.cOpen {
			if o == id {
				return
			}
		}
		r.cOpen = append(r.cOpen, id)
		return
	}
	for i, o := range r.cOpen {
		if o == id {
			r.cOpen = append(r.cOpen[:i:i], r.cOpen[i+1:]...)
			return
		}
	}
}

// resolveComments replaces the sentinels of a paragraph and puts the comment marks on the nodes
// the open ranges cover.
func (r *reader) resolveComments(nodes []*Node) []*Node {
	if !r.modelComments {
		return nodes
	}
	out := nodes[:0:0]
	for _, n := range nodes {
		switch n.Type {
		case sentCommentStart:
			r.commentBoundary(true, n.str("id"))
		case sentCommentEnd:
			r.commentBoundary(false, n.str("id"))
		case sentCommentRef:
			id := n.str("id")
			if !r.cAnchored[id] {
				if r.cAnchored == nil {
					r.cAnchored = map[string]bool{}
				}
				r.cAnchored[id] = true
				out = append(out, &Node{Type: NodeCommentAnchor, Attrs: map[string]any{"id": id}})
			}
		default:
			if len(r.cOpen) > 0 {
				marks := copyMarks(n.Marks)
				for _, id := range r.cOpen {
					marks = append(marks, newMark(MarkComment, "id", id))
				}
				sortMarks(marks)
				n.Marks = marks
				if r.cAnchored == nil {
					r.cAnchored = map[string]bool{}
				}
				for _, id := range r.cOpen {
					r.cAnchored[id] = true
				}
			}
			out = append(out, n)
		}
	}
	return out
}
