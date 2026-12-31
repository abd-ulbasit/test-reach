package snap

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
)

// elfObject is a small arm64 object file, the form C code takes in a .syso: one note section
// holding the given text, and the symbol table the linker insists on.
func elfObject(note string) []byte {
	names := "\x00.note.test\x00.symtab\x00.strtab\x00.shstrtab\x00"
	at := func(s string) uint32 { return uint32(bytes.Index([]byte(names), []byte(s))) }
	const headerLen, sectionLen, symbolLen = 64, 64, 24
	body := []byte(note)
	symbols, strings := make([]byte, symbolLen), []byte{0}
	offset := uint64(headerLen)
	var data bytes.Buffer
	sections := []elf.Section64{{}}
	add := func(s elf.Section64, b []byte) {
		s.Off, s.Size, s.Addralign = offset, uint64(len(b)), 1
		data.Write(b)
		offset += uint64(len(b))
		sections = append(sections, s)
	}
	add(elf.Section64{Name: at(".note.test"), Type: uint32(elf.SHT_PROGBITS)}, body)
	add(elf.Section64{Name: at(".symtab"), Type: uint32(elf.SHT_SYMTAB), Link: 3, Info: 1, Entsize: symbolLen}, symbols)
	add(elf.Section64{Name: at(".strtab"), Type: uint32(elf.SHT_STRTAB)}, strings)
	add(elf.Section64{Name: at(".shstrtab"), Type: uint32(elf.SHT_STRTAB)}, []byte(names))
	h := elf.Header64{Type: uint16(elf.ET_REL), Machine: uint16(elf.EM_AARCH64), Version: 1, Shoff: offset,
		Ehsize: headerLen, Shentsize: sectionLen, Shnum: uint16(len(sections)), Shstrndx: uint16(len(sections) - 1)}
	copy(h.Ident[:], "\x7fELF\x02\x01\x01")
	var out bytes.Buffer
	binary.Write(&out, binary.LittleEndian, h)
	out.Write(data.Bytes())
	binary.Write(&out, binary.LittleEndian, sections)
	return out.Bytes()
}
