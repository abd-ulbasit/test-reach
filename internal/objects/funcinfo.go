package objects

// What a function has besides its instructions: stack maps, frame sizes and the inline tree
// (they steer the garbage collector, panics and stack walks), and line tables (only code that asks for its position sees them).

import (
	"encoding/binary"
	"regexp"
	"strconv"
)

var moduleVersion = regexp.MustCompile(`@v[^/]*`)

type lineStreams struct{ with, without stream }

func (l *lineStreams) str(v string) {
	l.with.str(v)
	l.without.str(v)
}

func (l *lineStreams) file(path string) {
	l.with.str(path)
	l.without.str(moduleVersion.ReplaceAllString(path, ""))
}

func (e *encoder) function(i int) (frame, line, noVersion rec, err error) {
	var f stream
	var l lineStreams
	file := func(k int32) string {
		if k < 0 || int(k) >= len(e.o.files) {
			return "?" + strconv.Itoa(int(k))
		}
		return e.o.files[k]
	}
	for _, a := range e.o.auxs[i] {
		f.num(int64(a.typ))
		l.str(strconv.Itoa(int(a.typ)))
		switch a.typ {
		case auxFuncInfo:
			e.funcInfo(&f, &l, e.auxData(a.sym), file)
		case auxFuncdata:
			if k, ok := e.o.local(a.sym); ok && !a.sym.isZero() && k < e.o.defs {
				c := e.content(k)
				f.str(string(c.Sum[:]))
				f.deps = append(f.deps, c.Deps...)
				f.refs = append(f.refs, c.Refs...)
			} else {
				e.ref(&f, a.sym, false)
			}
		case auxPcsp, auxPcdata:
			f.str(string(e.auxData(a.sym)))
		case auxPcinline:
			// Which instruction belongs to which inlined call. runtime.Caller counts inlined
			// calls as frames, so it names another function when this changes.
			f.str(string(e.auxData(a.sym)))
		case auxPcline:
			l.str(string(e.auxData(a.sym)))
		case auxPcfile:
			e.pcFile(&l, e.auxData(a.sym), file)
		}
	}
	// The line fingerprints hold no names: those of inlined functions are in the frame one.
	line, noVersion = l.with.rec(), l.without.rec()
	noVersion.Deps, noVersion.Refs = line.Deps, nil
	return f.rec(), line, noVersion, e.err
}

// funcInfo reads cmd/internal/goobj.FuncInfo: sizes and ids, start line, files, inline tree.
func (e *encoder) funcInfo(f *stream, l *lineStreams, d []byte, file func(int32) string) {
	if len(d) < 20 {
		e.fail("short function information")
		return
	}
	f.str(string(d[:12])) // args, locals, function id, flags
	l.str("start " + strconv.Itoa(int(int32(e.u32(d, 12)))))
	p := 20 + 4*int(e.u32(d, 16)) // the file numbers: the pc-file table below names them
	n := int(e.u32(d, p))
	if e.err != nil || len(d) != p+4+24*n {
		e.fail("function information has an unknown layout")
		return
	}
	// The inline tree. Which function was inlined under which parent, and at which
	// instruction, is frame data: it decides what a stack walk reports. Where the call was
	// written is line data.
	for k := range n {
		at := p + 4 + 24*k
		f.str("inline under " + strconv.Itoa(int(int32(e.u32(d, at)))) + " at " + strconv.Itoa(int(int32(e.u32(d, at+20)))))
		l.file(file(int32(e.u32(d, at+4))))
		l.str(strconv.Itoa(int(int32(e.u32(d, at+8)))))
		if r := (symRef{e.u32(d, at+12), e.u32(d, at+16)}); e.o.check(r) != nil {
			e.fail("inline tree points nowhere")
		} else {
			e.ref(f, r, false)
		}
	}
}

// pcFile rewrites a pc-value table with file names in place of file numbers.
func (e *encoder) pcFile(l *lineStreams, p []byte, file func(int32) string) {
	val := int32(-1)
	for first := true; len(p) > 0; first = false {
		u, n := binary.Uvarint(p)
		if n <= 0 {
			e.fail("broken pc table")
			return
		}
		p = p[n:]
		if u == 0 && !first {
			break
		}
		d := int32(uint32(u) >> 1)
		if u&1 != 0 {
			d = ^d
		}
		val += d
		pc, n := binary.Uvarint(p)
		if n <= 0 {
			e.fail("broken pc table")
			return
		}
		p = p[n:]
		l.str(strconv.FormatUint(pc, 10))
		l.file(file(val))
	}
}
