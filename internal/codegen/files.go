package codegen

import (
	"fmt"

	"github.com/xinchentechnote/fin-protoc/internal/model"
)

// Files collects outputs without letting later packets or support files
// overwrite a name that has already been emitted.
type Files struct {
	content map[string][]byte
	owners  map[string]string
	err     error
}

func (f *Files) Add(name, owner, content string) {
	if f.err != nil {
		return
	}
	if f.content == nil {
		f.content = make(map[string][]byte)
		f.owners = make(map[string]string)
	}
	if first, ok := f.owners[name]; ok {
		f.err = fmt.Errorf("conflicting output file %q for %s and %s", name, first, owner)
		return
	}
	f.owners[name] = owner
	f.content[name] = []byte(content)
}

// Result returns no files if any name was ambiguous.
func (f *Files) Result() (map[string][]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.content, nil
}

// PacketFile renders each packet once in the given order, then allocates
// the final file at its exact size. Each section owns its trailing newlines.
func PacketFile(header, footer string, packets []*model.Packet, render func(*model.Packet) string) []byte {
	sections := make([]string, len(packets))
	size := len(header) + len(footer)
	for i, packet := range packets {
		sections[i] = render(packet)
		size += len(sections[i])
	}
	file := make([]byte, 0, size)
	file = append(file, header...)
	for _, section := range sections {
		file = append(file, section...)
	}
	return append(file, footer...)
}
