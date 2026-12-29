// Package registry lists the protocols a user can choose, by name.
package registry

import (
	"maps"
	"slices"

	"github.com/Anthya1104/quorum-election-cli/internal/core/bully"
	"github.com/Anthya1104/quorum-election-cli/internal/core/raft"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

// Default is the name of the protocol that runs when none is chosen.
const Default = "raft"

// protocols maps each name to its protocol. A key equals the protocol's Name.
var protocols = map[string]func() *protocol.Protocol{
	"bully": bully.Protocol,
	"raft":  raft.Protocol,
}

// Lookup returns the protocol called name, or nil and false when there is none.
func Lookup(name string) (*protocol.Protocol, bool) {
	newProtocol, ok := protocols[name]
	if !ok {
		return nil, false
	}
	return newProtocol(), true
}

// Names returns every name Lookup knows, in alphabetical order.
func Names() []string {
	return slices.Sorted(maps.Keys(protocols))
}
