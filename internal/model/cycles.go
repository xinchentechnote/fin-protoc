package model

import "strings"

// The generators inline packet values or recursively build sample messages.
// A cycle through an object, repeat or match would make that expansion unbounded.
// Walk packet identities so an inline name cannot shadow a top-level packet.
// Record the postorder during the cycle check so single-file generators
// can emit types without maintaining their own traversal state.
func (m *BinaryModel) resolvePacketOrder() {
	m.DependencyOrder = make([]*Packet, 0, len(m.Packets))
	const done = -1
	// Zero means unseen. Positive values are one-based positions on the path.
	state := make(map[*Packet]int, len(m.Packets))
	var path []string
	var visit func(*Packet, int, int)
	visit = func(packet *Packet, line, column int) {
		if packet == nil || state[packet] == done {
			return // Missing references were already diagnosed during linking.
		}
		if index := state[packet]; index > 0 {
			cycle := strings.Join(path[index-1:], " -> ") + " -> " + packet.Name
			m.AddSyntaxError(&SyntaxError{Line: line, Column: column, Msg: "Cyclic packet reference: " + cycle})
			return
		}
		path = append(path, packet.Name)
		state[packet] = len(path)
		for _, field := range packet.Fields {
			switch attr := field.Attr.(type) {
			case *ObjectFieldAttribute:
				visit(attr.RefPacket, field.Line, field.Column)
			case *MatchFieldAttribute:
				for pair := range attr.Targets() {
					visit(m.PacketsMap[pair.Value], pair.Line, pair.Column)
				}
			}
		}
		path = path[:len(path)-1]
		state[packet] = done
		m.DependencyOrder = append(m.DependencyOrder, packet)
	}
	// Preserve declaration order for independent packets, with the root
	// last unless another packet depends on it.
	for _, packet := range m.Packets {
		if packet != m.RootPacket {
			visit(packet, packet.Line, packet.Column)
		}
	}
	if root := m.RootPacket; root != nil {
		visit(root, root.Line, root.Column)
	}
}
