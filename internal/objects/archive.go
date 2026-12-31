package objects

// Splits a package archive into Go objects and everything else. What the program can be changed
// by is either read into symbols or reported in foreign, never skipped in silence.

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
)

// member is one Go object of an archive.
type member struct {
	name      string // unique within the archive
	goVersion string
	obj       *object
}

// foreign is a part of an archive that no symbol covers.
type foreign struct {
	Name string
	Sum  Hash
}

type archive struct {
	goVersion string
	objects   []member
	foreign   []foreign
}

func parseArchive(b []byte) (a *archive, err error) {
	// The checks above should leave nothing to panic. This keeps a mistake in them from being
	// anything worse than an error.
	defer func() {
		if r := recover(); r != nil {
			a, err = nil, damaged(fmt.Sprint(r))
		}
	}()
	if !bytes.HasPrefix(b, []byte("!<arch>\n")) {
		return nil, damaged("not an archive")
	}
	a = &archive{}
	seen := map[string]int{}
	for p := 8; p < len(b); {
		if p+60 > len(b) || string(b[p+58:p+60]) != "`\n" {
			return nil, damaged("broken archive member header")
		}
		name := strings.TrimRight(string(b[p:p+16]), " ")
		size, err := strconv.Atoi(strings.TrimRight(string(b[p+48:p+58]), " "))
		if err != nil || size < 0 || size > len(b)-p-60 {
			return nil, damaged("broken archive member size")
		}
		body := b[p+60 : p+60+size]
		p += 60 + size + size&1
		// Names are cut to 16 bytes, so two members can share one.
		if seen[name]++; seen[name] > 1 {
			name += "#" + strconv.Itoa(seen[name])
		}
		if err := a.add(name, body); err != nil {
			return nil, fmt.Errorf("member %s: %w", name, err)
		}
	}
	if len(a.objects) == 0 {
		return nil, damaged("no Go object in the archive")
	}
	return a, nil
}

func (a *archive) add(name string, body []byte) error {
	// __.PKGDEF is the export data: the compiler reads it to build importers, the linker skips
	// it. Whatever it changes in an importer shows up in the importer's own object.
	if name == "__.PKGDEF" {
		return nil
	}
	if !bytes.HasPrefix(body, []byte("go object ")) {
		// C objects, .syso files, and the empty markers preferlinkext and dynimportfail that
		// change how the linker works.
		a.foreign = append(a.foreign, foreign{name, sha256.Sum256(body)})
		return nil
	}
	i := bytes.Index(body, []byte("\n!\n"))
	if i < 0 {
		return damaged("Go object without the end of its text header")
	}
	lines := strings.Split(string(body[:i]), "\n")
	first := strings.Fields(lines[0])
	if len(first) < 5 {
		return damaged("short first line in Go object")
	}
	v := first[4]
	if _, err := versionFor(v); err != nil {
		return err
	}
	if a.goVersion != "" && a.goVersion != v {
		return fmt.Errorf("objects of two Go versions in one archive: %s and %s", a.goVersion, v)
	}
	a.goVersion = v
	// The build id is a hash of the inputs, and "main" repeats the package name. Any other
	// line, for example the cgo directives the linker obeys, is bytes we cannot explain.
	var rest []string
	for _, l := range lines[1:] {
		if l != "" && l != "main" && !strings.HasPrefix(l, "build id ") {
			rest = append(rest, l)
		}
	}
	if len(rest) > 0 {
		a.foreign = append(a.foreign, foreign{name + " header", sha256.Sum256([]byte(strings.Join(rest, "\n")))})
	}
	obj, err := parseObject(body[i+3:])
	if err != nil {
		return err
	}
	a.objects = append(a.objects, member{name, v, obj})
	return nil
}
