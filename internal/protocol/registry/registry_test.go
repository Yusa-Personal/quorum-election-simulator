package registry

import (
	"slices"
	"testing"
)

func TestLookupKnownNames(t *testing.T) {
	for _, name := range Names() {
		p, ok := Lookup(name)
		if !ok || p == nil {
			t.Errorf("Lookup(%q) = %v, %v, want a protocol", name, p, ok)
			continue
		}
		if p.Name != name {
			t.Errorf("Lookup(%q).Name = %q", name, p.Name)
		}
	}
}

func TestLookupUnknownNames(t *testing.T) {
	for _, name := range []string{"", "nosuch", "Raft"} {
		if p, ok := Lookup(name); ok || p != nil {
			t.Errorf("Lookup(%q) = %v, %v, want nil, false", name, p, ok)
		}
	}
}

func TestNames(t *testing.T) {
	names := Names()
	for _, want := range []string{"bully", "raft"} {
		if !slices.Contains(names, want) {
			t.Errorf("Names() = %v, want %s in it", names, want)
		}
	}
	if !slices.Contains(names, Default) {
		t.Errorf("Names() = %v, want Default %q in it", names, Default)
	}
}
