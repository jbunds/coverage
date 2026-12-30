package main

import (
	"bytes"
	"cmp"
	"go/ast"
	"go/scanner"
	"go/token"
	"go/types"
	"html"
	"slices"
	"sort"
	"strings"

	"golang.org/x/tools/cover"
)

// profileBlock maps a coverage profile range to
// its absolute byte offsets in the source file.
type profileBlock struct {
	startOffset int // absolute byte offset of the block's start position in the source
	endOffset   int // absolute byte offset of the block's end   position in the source
	count       int // execution count (0 = missed, >0 = hit)
}

// funcSpan identifies a top-level function in
// a source file by name and byte offsets.
type funcSpan struct {
	name        string // function name (for display / debugging)
	startOffset int    // absolute byte offset of the start of the declaration (receiver or `func` keyword)
	endOffset   int    // absolute byte offset just past the closing `}`
}

// srcSpan is a contiguous range of source bytes with its syntax class.
//
// It is emitted immediately or buffered in pendingSpans between coverage boundaries.
type srcSpan struct {
	fragment []byte // the source bytes for this span
	absStart int    // absolute byte offset of the fragment's start in the source file
	synClass string // syntax classification (e.g., "kw", "call", "string")
}

// spanWriter accumulates buffered spans between coverage-class boundaries.
type spanWriter struct {
	buf          *strings.Builder // output HTML being built
	src          []byte           // full source file bytes (for computing gaps between spans)
	blocks       []*profileBlock  // coverage blocks for this file (passed to coverClass)
	pendingClass string           // coverage class of the currently-buffered group ("" = uncovered)
	pendingSpans []srcSpan        // spans buffered between coverage-class boundaries
	lastOffset   int              // absolute byte offset of the end of the last span written
	lastClass    string           // class of the currently-open <span>, or "" if none
}

// annotatedLine is a coverage-annotated single
// line of source code with func metadata.
type annotatedLine struct {
	text      string // annotated HTML for this line (spans, etc)
	funcIdx   int    // index into funcs, or -1 if not in a function
	isFuncEnd bool   // true on the last line of a function
}

// annotateSource scans src and returns one annotatedLine per source line.
func annotateSource(fileAST *ast.File, file *token.File, src []byte, typeInfo *types.Info, profile *cover.Profile) []annotatedLine {
	lineOffsets := computeLineOffsets(src)
	blocks      := computeBlockOffsets(file, profile.Blocks)
	funcSpans   := computeFuncSpans(fileAST, file)
	classifier  := buildSyntaxClassifier(fileAST, typeInfo)

	w := &spanWriter{
		buf:    new(strings.Builder),
		src:    src,
		blocks: blocks,
	}

	scnr := new(scanner.Scanner)
	scnr.Init(file, src, nil, scanner.ScanComments)

	for {
		pos, tok, lit := scnr.Scan()
		if tok == token.EOF {
			w.flushSpans()
			if w.lastOffset < len(src) {
				w.writeSpan(w.src[w.lastOffset:], w.lastOffset, "", "")
			}
			break
		}

		startOffset := file.Offset(pos)
		endOffset   := startOffset + len(lit)

		if lit == "" { // handle explicit and virtual punctuation tokens
			if tok == token.SEMICOLON && (startOffset >= len(src) || src[startOffset] != ';') {
				continue // virtual semicolon: zero source bytes
			}
			endOffset = startOffset + len(tok.String())
		}

		covClass := coverClass(blocks, startOffset, endOffset)
		synClass := classifier.classify(tok, pos)
		spans    := []srcSpan{{src[startOffset : endOffset], startOffset, synClass}}

		if tok == token.STRING && classifier.importPos[pos] {
			if importSpans := splitImportSpans(src, startOffset, endOffset, lit); importSpans != nil {
				spans = importSpans
			}
		}

		w.writeGroup(spans, covClass, startOffset, endOffset)
	}

	w.closeSpan()

	return finalizeLines(w.buf.String(), len(src), lineOffsets, funcSpans)
}

// writeGroup appends spans to the writer, writing uncovered spans immediately,
// and buffering spans in covered regions (flushed at the next class boundary).
func (w *spanWriter) writeGroup(spans []srcSpan, covClass string, startOffset, endOffset int) {
	if covClass != w.pendingClass {
		w.flushSpans()
		w.pendingClass = covClass
	}
	if w.pendingClass != "" {
		if startOffset > w.lastOffset {
			w.pendingSpans = append(w.pendingSpans, srcSpan{w.src[w.lastOffset : startOffset], w.lastOffset, ""})
		}
		w.pendingSpans = append(w.pendingSpans, spans...)
	} else {
		if startOffset > w.lastOffset {
			w.writeSpan(w.src[w.lastOffset : startOffset], w.lastOffset, "", "")
		}
		for _, s := range spans {
			w.writeSpan(s.fragment, s.absStart, "", s.synClass)
		}
	}
	w.lastOffset = endOffset
}

// flushSpans writes all pending spans to buf and resets the pendingSpans slice.
func (w *spanWriter) flushSpans() {
	for _, s := range w.pendingSpans {
		w.writeSpan(s.fragment, s.absStart, w.pendingClass, s.synClass)
	}
	w.pendingSpans = w.pendingSpans[:0]
}

// writeSpan writes a fragment to buf, wrapping it in a <span>
// element with coverage and syntax classes if non-empty.
//
// Adjacent spans sharing the same class(es) are coalesced.
func (w *spanWriter) writeSpan(fragment []byte, baseFileOffset int, baseCovClass, synClass string) {
	if bytes.IndexByte(fragment, '\n') < 0 { // fast path for the overwhelming majority of cases
		w.emitSpan(fragment, baseFileOffset, baseCovClass, synClass)
		return
	}
	w.writeMultiLineSpan(fragment, baseFileOffset, baseCovClass, synClass) // rare since statements are usually separated by whitespace
}

// writeMultiLineSpan splits a multi-line fragment across newlines and
// resolves absolute sub-line boundaries for coverage classification.
func (w *spanWriter) writeMultiLineSpan(fragment []byte, baseFileOffset int, baseCovClass, synClass string) {
	newline        := []byte("\n")
	lines          := bytes.SplitAfter(fragment, newline)
	relativeOffset := 0

	for _, line := range lines {
		if len(line) == 0 { continue }
		hasNewline := bytes.HasSuffix(line, newline)
		content    := line
		if hasNewline {
			content = line[:len(line) - 1]
		}
		if len(content) > 0 {
			w.emitSpan(content, baseFileOffset + relativeOffset, baseCovClass, synClass)
		}
		if hasNewline {
			w.closeSpan()
			w.buf.WriteByte('\n')
		}
		relativeOffset += len(line)
	}
}

// emitSpan writes fragment to buf, coalescing with the previous span
// if the set of resolved coverage and syntax classes is identical.
func (w *spanWriter) emitSpan(fragment []byte, absStart int, baseCovClass, synClass string) {
	covClass := baseCovClass
	if covClass == "" {
		covClass = coverClass(w.blocks, absStart, absStart + len(fragment))
	}

	classStr := ""
	switch {
	case covClass != "" && synClass != "":
		classStr = covClass + " " + synClass
	case covClass != "":
		classStr = covClass
	case synClass != "":
		classStr = synClass
	}

	if classStr == w.lastClass {
		writeEscaped(w.buf, fragment)
		return
	}

	if w.lastClass != "" {
		w.buf.WriteString("</span>")
	}

	if classStr != "" {
		w.buf.WriteString(`<span class="`)
		w.buf.WriteString(classStr)
		w.buf.WriteString(`">`)
		w.lastClass = classStr
	} else {
		w.lastClass = ""
	}

	writeEscaped(w.buf, fragment)
}

// closeSpan terminates any open <span> at the end of the buffer.
func (w *spanWriter) closeSpan() {
	if w.lastClass != "" {
		w.buf.WriteString("</span>")
		w.lastClass = ""
	}
}

// writeEscaped writes s to buf, HTML-escaping if s contains escapable chars.
func writeEscaped(buf *strings.Builder, s []byte) {
	for i := range len(s) {
		switch s[i] {
		case '<', '>', '&', '"', '\'':
			buf.WriteString(html.EscapeString(string(s)))
			return
		}
	}
	buf.Write(s)
}

// computeLineOffsets returns the byte offset of each line start in src.
func computeLineOffsets(src []byte) []int {
	offsets := []int{0}
	for i, ch := range src {
		if ch == '\n' {
			offsets = append(offsets, i + 1)
		}
	}
	return offsets
}

// computeBlockOffsets converts cover.ProfileBlock line / column positions to byte offsets.
//
// The first block on a given line starts at the line's beginning rather than at its
// StartCol, since the `go tool cover` reports the column of the first token on the line.
//
// computeBlockOffsets panics if the profile references a line beyond
// file.LineCount() (e.g., stale cov.out after source edit).
func computeBlockOffsets(file *token.File, blocks []cover.ProfileBlock) []*profileBlock {
	lineStarted := make(map[int]bool)
	out         := make([]*profileBlock, 0, len(blocks))

	for _, block := range blocks {
		startOffset := 0
		if !lineStarted[block.StartLine] {
			startOffset = file.Offset(file.LineStart(block.StartLine))
			lineStarted[block.StartLine] = true
		} else {
			startOffset = file.Offset(file.LineStart(block.StartLine)) + (block.StartCol - 1)
		}

		endOffset := file.Offset(file.LineStart(block.EndLine)) + (block.EndCol - 1)
		out        = append(out, &profileBlock{
			startOffset: startOffset,
			endOffset:   endOffset,
			count:       block.Count,
		})
	}

	slices.SortFunc(out, func(a, b *profileBlock) int {
		return cmp.Compare(a.endOffset, b.endOffset)
	})

	return out
}

// computeFuncSpans returns one funcSpan per top-level function in the file.
func computeFuncSpans(f *ast.File, file *token.File) (out []funcSpan) {
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok { continue }
		out = append(out, funcSpan{
			name:        fn.Name.Name,
			startOffset: file.Offset(fn.Pos()),
			endOffset:   file.Offset(fn.End()),
		})
	}
	return
}

// coverClass performs an O(log n) lookup over the sorted blocks
// slice to determine the coverage state ("hit", "miss", or "")
// of a specified byte offset range [start, end].
//
// precondition: blocks must be sorted in ascending order by endOffset
// and must be non-overlapping (guaranteed by `go tool cover`, which
// emits basic blocks).
func coverClass(blocks []*profileBlock, start, end int) string {
	idx := sort.Search(len(blocks), func(i int) bool {
		return blocks[i].endOffset >= end
	})
	if idx   <  len(blocks)             &&
	   start >= blocks[idx].startOffset &&
	   end   <= blocks[idx].endOffset   {
		if blocks[idx].count > 0 {
			return "hit"
		}
		return "miss"
	}
	return ""
}

// finalizeLines splits the rendered buffer into per-line entries
// and attaches function-span metadata.
func finalizeLines(raw string, srcLen int, lineOffsets []int, funcSpans []funcSpan) []annotatedLine {
	annotated := strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
	lines     := make([]annotatedLine, len(annotated))

	funcIdx := -1
	for i, text := range annotated {
		lines[i].text = text

		for funcIdx + 1 < len(funcSpans) && lineOffsets[i] >= funcSpans[funcIdx + 1].startOffset {
			funcIdx++
		}

		idx := -1
		if funcIdx >= 0 && lineOffsets[i] < funcSpans[funcIdx].endOffset {
			idx = funcIdx
		}

		lines[i].funcIdx = idx
		nextOffset      := srcLen
		if i + 1 < len(lineOffsets) {
			nextOffset = lineOffsets[i + 1]
		}
		lines[i].isFuncEnd = idx        >= 0 &&
		                     nextOffset >= funcSpans[idx].endOffset
	}

	return lines
}

// splitImportSpans splits an import path string literal into prefix,
// base (filename), and suffix sub-spans for syntax highlighting.
func splitImportSpans(src []byte, startOffset, endOffset int, lit string) []srcSpan {
	if idx := strings.LastIndex(lit, "/"); idx > 0 {
		lastSlash := startOffset + idx
		return []srcSpan{
			{src[startOffset   : lastSlash + 1], startOffset,   "string"},
			{src[lastSlash + 1 : endOffset - 1], lastSlash + 1, ""      },
			{src[endOffset - 1 : endOffset    ], endOffset - 1, "string"},
		}
	}
	return nil
}
