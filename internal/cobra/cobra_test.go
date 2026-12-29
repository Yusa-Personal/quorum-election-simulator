package cobra

import (
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/Anthya1104/quorum-election-cli/internal/protocol/registry"
)

// testRoot returns the command every test shares. InitCLI registers flags on package
// variables and panics when it runs twice in one process.
var testRoot = sync.OnceValue(InitCLI)

// Both commands refuse an unknown protocol before they start a cluster. A command that
// started one would not return.
func TestUnknownProtocol(t *testing.T) {
	root := testRoot()
	// Undo what SetOut, SetErr, SetArgs and Execute leave in the shared command.
	t.Cleanup(func() {
		root.SetOut(nil)
		root.SetErr(nil)
		root.SetArgs(nil)
		f := root.PersistentFlags().Lookup("protocol")
		if err := f.Value.Set(f.DefValue); err != nil {
			t.Errorf("reset --protocol: %v", err)
		}
		f.Changed = false
	})
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)

	for _, command := range []string{"play", "serve"} {
		for _, name := range []string{"nosuch", ""} {
			root.SetArgs([]string{command, "--protocol", name})
			err := root.Execute()
			if err == nil {
				t.Errorf("%s --protocol %q returned no error", command, name)
				continue
			}
			for _, valid := range registry.Names() {
				if !strings.Contains(err.Error(), valid) {
					t.Errorf("%s --protocol %q: error %q does not list %q", command, name, err, valid)
				}
			}
		}
	}
}

func TestProtocolFlagDefault(t *testing.T) {
	if f := testRoot().PersistentFlags().Lookup("protocol"); f == nil || f.DefValue != registry.Default {
		t.Errorf("--protocol flag = %+v, want default %q", f, registry.Default)
	}
	if err := checkProtocol(registry.Default); err != nil {
		t.Errorf("checkProtocol(%q) = %v", registry.Default, err)
	}
}
