package codegen

import (
	"iter"
	"strconv"

	"github.com/xinchentechnote/fin-protoc/internal/model"
)

// TestInstance describes one generated test variable and the variables that
// supply its object fields and selected match branches.
type TestInstance struct {
	Name     string
	Packet   *model.Packet
	Children map[*model.Field]string
}

// TestInstances visits children before their parent. Allocate a fresh local
// per occurrence, even when several fields refer to the same packet type.
func (g Context) TestInstances(root *model.Packet, name string) iter.Seq[TestInstance] {
	return func(yield func(TestInstance) bool) {
		next := 0
		var visit func(*model.Packet, string) bool
		visit = func(p *model.Packet, name string) bool {
			instance := TestInstance{Name: name, Packet: p}
			for _, f := range p.Fields {
				var child *model.Packet
				switch attr := f.Attr.(type) {
				case *model.ObjectFieldAttribute:
					child = attr.RefPacket
				case *model.MatchFieldAttribute:
					child = g.Model().PacketsMap[attr.MatchPairs[0].Value]
				default:
					continue
				}
				next++
				local := "child" + strconv.Itoa(next)
				if !visit(child, local) {
					return false
				}
				if instance.Children == nil {
					instance.Children = make(map[*model.Field]string)
				}
				instance.Children[f] = local
			}
			return yield(instance)
		}
		visit(root, name)
	}
}
