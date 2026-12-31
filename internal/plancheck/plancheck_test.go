package plancheck

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const testGUID = "2bf89d84-12d8-42c6-87e6-acba61d4c983"

func TestDecodeDropsEverythingOutsideTheContract(t *testing.T) {
	const private = "private absence reason"
	result, err := Decode([]byte(`{"status":"blocked","version":"v1\u001b[31m","shadow":true,"checkedCount":1,"message":"` + private + `",
		"findings":[{"code":"PC004","action":"` + private + `","message":"` + private + `","userGuid":"` + testGUID + `","noteGuid":"` + private + `"},{}],
		"preview":[{"action":"moveWorkorder","workorderGuid":"` + testGUID + `","reason":"` + private + `"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"status":"blocked","version":"","shadow":true,"checkedCount":1,` +
		`"findings":[{"action":"unknown","code":"PC004","userGuid":"` + testGUID + `"},{"code":"unknown"}],` +
		`"preview":[{"action":"moveWorkorder","workorderGuid":"` + testGUID + `"}],"waivers":[]}`
	if string(encoded) != want {
		t.Fatalf("json = %s\nwant   %s", encoded, want)
	}
	for _, locale := range []string{"en", "is"} {
		var out bytes.Buffer
		if err := result.Write(&out, locale); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), private) || strings.Contains(out.String(), "\x1b") || !strings.Contains(out.String(), catalog[locale].unknownCode) {
			t.Fatalf("%s output = %q", locale, out.String())
		}
	}
}

func TestDecodeKeepsApprovedExceptionsApart(t *testing.T) {
	answer := func(status, findings string) []byte {
		return []byte(`{"status":"` + status + `","version":"v1:9f2c","shadow":false,"checkedCount":2,"findings":[` + findings + `],"preview":[],
			"waivers":[{"code":"PC001","entryGuid":null,"workorderGuid":"` + testGUID + `","reason":"private reason",
			"approvedByName":"Anna \u001b[31mJónsdóttir","approvedAtUtc":"2027-01-11T09:30:00.1234567"}]}`)
	}
	for _, tc := range []struct{ status, findings, want string }{
		{"waived", ``, statusWaived},
		{"clean", ``, statusWaived},
		{"waived", `{"code":"PC005","action":"reduceHours"}`, statusBlocked},
	} {
		result, err := Decode(answer(tc.status, tc.findings))
		if err != nil {
			t.Fatal(err)
		}
		if result.Status != tc.want || result.ExitCode() != ExitBlocked {
			t.Fatalf("%s with findings [%s] = %s", tc.status, tc.findings, result.Status)
		}
		encoded, err := json.Marshal(result.Waivers)
		if err != nil {
			t.Fatal(err)
		}
		want := `[{"approvedAtUtc":"2027-01-11T09:30:00Z","approvedByName":"Anna [31mJónsdóttir","code":"PC001","workorderGuid":"` + testGUID + `"}]`
		if string(encoded) != want {
			t.Fatalf("waivers = %s\nwant      %s", encoded, want)
		}
		var out bytes.Buffer
		if err := result.Write(&out, "en"); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "Approved exceptions (1):") || !strings.Contains(out.String(), "Jónsdóttir · 2027-01-11T09:30:00Z") || strings.Contains(out.String(), "\x1b") {
			t.Fatalf("output = %q", out.String())
		}
	}
}

func TestDecodeRejectsUnreadableAnswers(t *testing.T) {
	for _, answer := range []string{
		``, `null`, `[]`, `{}`, `<html>`,
		`{"status":"clean","version":"v1","checkedCount":1,"findings":[]}`,
		`{"status":"clean","version":"v1","shadow":false,"findings":[]}`,
		`{"status":"clean","version":"v1","shadow":false,"checkedCount":1,"findings":null}`,
		`{"status":"clean","version":"v1","shadow":false,"checkedCount":1,"findings":[null]}`,
		`{"status":"","version":"v1","shadow":false,"checkedCount":1,"findings":[]}`,
	} {
		if result, err := Decode([]byte(answer)); err == nil {
			t.Errorf("Decode(%s) = %+v, want an error", answer, result)
		}
	}
}

func TestLocalesTranslateTheSameKeys(t *testing.T) {
	english, icelandic := catalog["en"], catalog["is"]
	for name, pair := range map[string][2]map[string]string{
		"statuses": {english.statuses, icelandic.statuses},
		"codes":    {english.codes, icelandic.codes},
		"actions":  {english.actions, icelandic.actions},
	} {
		if len(pair[0]) != len(pair[1]) {
			t.Errorf("%s differ in size", name)
		}
		for key := range pair[0] {
			if pair[0][key] == "" || pair[1][key] == "" {
				t.Errorf("%s lacks a translation of %q", name, key)
			}
		}
	}
}
