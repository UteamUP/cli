package cmd

import "testing"

// "it" is an alias of the itmanagement domain. A separate top-level "it" command would hide it.
func TestITMapCommandsAreReachable(t *testing.T) {
	for _, name := range []string{"show", "links", "impact", "confirm", "reject"} {
		found, rest, err := rootCmd.Find([]string{"it", "map", name})
		if err != nil || len(rest) != 0 || found.Name() != name || found.Parent().Name() != "map" {
			t.Errorf("ut it map %s resolves to %q with %v left, err %v", name, found.Name(), rest, err)
		}
	}
}
