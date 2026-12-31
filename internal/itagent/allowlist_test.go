package itagent

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func listed(name string) AllowedCommand {
	return AllowedCommand{Name: name, SHA256: strings.Repeat("c", 64), PolicySHA256: strings.Repeat("d", 64),
		RegisteredBy: "55555555-5555-4555-8555-555555555555", Runtime: "bash", TimeoutSeconds: 30, MaxOutputBytes: 4096}
}

func TestAllowRaisesVersionAndSequence(t *testing.T) {
	r := newUpdateRig(t)
	_, err := r.allow(listed("check_disk"))
	must(t, err)
	_, err = r.allow(listed("Check_Disk"))
	must(t, err)
	list, err := r.store.loadAllowlist()
	must(t, err)
	if list.Sequence != 2 || len(list.Commands) != 1 || list.Commands[0].Version != 2 {
		t.Fatalf("unexpected list: %+v", list)
	}

	bad := listed("other")
	bad.Runtime = "ruby"
	if _, err = r.allow(bad); err == nil {
		t.Error("an unknown runtime was accepted")
	}

	must(t, r.store.write(allowlistFile, []byte(`{"sequence":`)))
	if _, err = r.allow(listed("check_disk")); err == nil {
		t.Error("a damaged list was replaced, so the sequence went back")
	}

	must(t, r.remove())
	if _, err = os.Stat(r.stateDir); !os.IsNotExist(err) {
		t.Error("remove left the command list behind")
	}
}

func TestAllowNeedsAnEnrollment(t *testing.T) {
	h := &host{stateDir: testStore(t).dir}
	if _, err := h.allow(listed("check_disk")); err == nil {
		t.Fatal("a command was listed without an enrollment")
	}
}

func TestSimultaneousAllowsLoseNothing(t *testing.T) {
	r := newUpdateRig(t)
	const count = 12
	var wg sync.WaitGroup
	for i := range count {
		wg.Go(func() {
			deadline := time.Now().Add(20 * time.Second)
			for {
				_, err := r.allow(listed(fmt.Sprintf("command_%d", i)))
				if err == nil {
					return
				}
				// A second command is refused while the first holds the lock, never half done.
				if !strings.Contains(err.Error(), "is running") || time.Now().After(deadline) {
					t.Error(err)
					return
				}
				time.Sleep(time.Millisecond)
			}
		})
	}
	wg.Wait()
	list, err := r.store.loadAllowlist()
	must(t, err)
	if list.Sequence != count || len(list.Commands) != count {
		t.Fatalf("lost a change: sequence %d, %d commands", list.Sequence, len(list.Commands))
	}
}
