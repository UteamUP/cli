package registry

import "testing"

func TestWorkorderQueueCountsDoNotSelectAnotherDeviceOrStartASync(t *testing.T) {
	req, err := runRegisteredDomainCommand(t, "sync", "workorder-queues")
	if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != "/api/v1/sync/workorder-queues" ||
		len(req[0].query) != 0 || len(req[0].body) != 0 {
		t.Fatal("expected one read of the caller's own observations", err)
	}
	for _, args := range [][]string{{"workorder-queues", "someone"}, {"workorder-queues", "--device-id", "another"},
		{"workorder-queues", "--actor-guid", "8ec480af-590b-4415-9f6d-826c50233ffc"}, {"workorder-queues", "--retry"}} {
		if calls, err := runRegisteredDomainCommand(t, "sync", args...); err == nil || len(calls) > 0 {
			t.Fatalf("unexpected request for %v", args)
		}
	}
}
