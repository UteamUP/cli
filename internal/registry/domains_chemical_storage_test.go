package registry

import "testing"

func TestChemicalStorageChecksTwoGUIDsAndCannotMoveAnything(t *testing.T) {
	const chemical = "11111111-1111-4111-8111-111111111111"
	const bin = "22222222-2222-4222-8222-222222222222"
	req, err := runRegisteredDomainCommand(t, "chemical", "can-store", chemical, bin)
	if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != "/api/chemical/by-guid/"+chemical+"/storage/"+bin || len(req[0].body) != 0 {
		t.Fatal("a review must be bound to the exact chemical and shelf", err)
	}
	for _, args := range [][]string{{"can-store", chemical}, {"can-store", chemical, "E-2"}, {"can-store", emptyUUIDValue, bin}, {"can-store", chemical, bin, "--move"}} {
		if req, err := runRegisteredDomainCommand(t, "chemical", args...); err == nil || len(req) != 0 {
			t.Error("invalid storage check reached the network")
		}
	}
}
