package cobra

import (
	"io"
	"strings"
	"testing"

	"github.com/Anthya1104/quorum-election-cli/internal/protocol/registry"
)

// Both commands refuse an unknown protocol before they start a cluster. A command that
// started one would not return.
func TestUnknownProtocol(t *testing.T) {
	root := InitCLI()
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
	if f := rootCmd.PersistentFlags().Lookup("protocol"); f == nil || f.DefValue != registry.Default {
		t.Errorf("--protocol flag = %+v, want default %q", f, registry.Default)
	}
	if err := checkProtocol(registry.Default); err != nil {
		t.Errorf("checkProtocol(%q) = %v", registry.Default, err)
	}
}
