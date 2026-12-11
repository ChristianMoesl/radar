package client

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestDecodeListRefusesAmbiguousMembers(t *testing.T) {
	for _, tc := range []struct{ name, output string }{
		{"same_name", `[{"name":"PRIVATE-first","name":"fixture","id":"one","status":"running"}]`},
		{"same_value", `[{"name":"fixture","name":"fixture","id":"one"}]`},
		{"escaped_name", `[{"na\u006de":"PRIVATE-first","name":"fixture","id":"one"}]`},
		{"case_name", `[{"NAME":"PRIVATE-first","name":"fixture","id":"one"}]`},
		{"reverse_case_name", `[{"name":"PRIVATE-first","Name":"fixture","id":"one"}]`},
		{"id", `[{"name":"fixture","id":"PRIVATE-replacement","id":"one"}]`},
		{"case_id", `[{"name":"fixture","ID":"PRIVATE-replacement","id":"one"}]`},
		{"status", `[{"name":"fixture","id":"one","status":"stopped","status":"running"}]`},
		{"unicode_status", `[{"name":"fixture","id":"one","ſtatus":"stopped","status":"running"}]`},
		{"mounts", `[{"name":"fixture","mounts":["/PRIVATE"],"mounts":[]}]`},
		{"workspaces", `[{"name":"fixture","workspaces":["/PRIVATE"],"workspaces":[]}]`},
		{"foreign", `[{"name":"fixture","id":"one"},{"name":"PRIVATE-foreign","id":"two","id":"three"}]`},
		{"extension", `[{"name":"fixture","future":{"value":"PRIVATE"},"future":null}]`},
		{"unicode_extension", `[{"name":"fixture","key":"PRIVATE","KEY":1}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := DecodeList[Runtime](tc.output); err == nil || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal("ambiguous row accepted or private member echoed")
			}
			if _, err := DecodeList[map[string]json.RawMessage](tc.output); err == nil || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal("map decoding erased ambiguity")
			}
		})
	}
}

func TestDecodeListUniqueMembersKeepNativeExtensions(t *testing.T) {
	for _, output := range []string{
		`[]`,
		`[{"name":"fixture","id":"one","status":"running","workspaces":["/work"],"mounts":["/work:ro"],"future":{"large":123456789012345678901234567890,"nested":[null,true,{"text":"{[PRIVATE]}"}]}}]`,
		`[{"NAME":"fixture","ID":"one","STATUS":"running"}]`,
		`[{"na\u006de":"fixture","id":"one"},{"name":"other","id":"two"}]`,
		`[{"key":1,"keys":2,"other":3}]`,
	} {
		var want []Runtime
		if err := json.Unmarshal([]byte(output), &want); err != nil {
			t.Fatal(err)
		}
		got, err := DecodeList[Runtime](output)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatal("unique native row changed", err)
		}
		var maps []map[string]json.RawMessage
		_ = json.Unmarshal([]byte(output), &maps)
		actual, err := DecodeList[map[string]json.RawMessage](output)
		if err != nil || !reflect.DeepEqual(actual, maps) {
			t.Fatal("unknown native extensions were discarded", err)
		}
	}
}

func TestFindRuntimeIdentityAmbiguousMembersAreNotPresenceOrAbsence(t *testing.T) {
	for _, row := range []string{
		`{"name":"fixture","name":"other","id":"one","status":"running"}`,
		`{"name":"fixture","id":"PRIVATE-replacement","id":"one","status":"running"}`,
		`{"name":"fixture","id":"one","status":"stopped","status":"running"}`,
		`{"name":"fixture","id":"one","ſtatus":"stopped","status":"running"}`,
		`{"name":"other","id":"PRIVATE-first","id":"two"}`,
	} {
		for _, identity := range []bool{false, true} {
			r := &fakeRunner{installed: map[string]bool{"sbx": true}, output: "[" + row + "]"}
			c := New(r)
			var actual *Runtime
			var err error
			if identity {
				actual, err = c.FindRuntimeIdentity(context.Background(), "fixture", "one")
			} else {
				actual, err = c.FindRuntime(context.Background(), "fixture")
			}
			if err == nil || actual != nil || strings.Contains(err.Error(), "PRIVATE") {
				t.Error("ambiguous complete listing became runtime evidence")
			}
			if len(r.calls) != 1 || !reflect.DeepEqual(r.calls[0].args, []string{"ls", "--json"}) {
				t.Fatal("ambiguous listing caused fallback or mutation")
			}
		}
	}
}

func TestListAmbiguousMembersRefusesBeforeWindowsTranslation(t *testing.T) {
	r := &fakeRunner{output: `[{"name":"fixture","id":"one","mounts":["C:\\PRIVATE"],"mounts":[]}]`}
	if _, err := windowsClient(r).Run(context.Background(), "", "ls", "--json"); err == nil || strings.Contains(err.Error(), "PRIVATE") {
		t.Fatal("Windows normalization erased ambiguous native members")
	}
	if len(r.calls) != 1 || r.calls[0].name != "sbx.exe" || !reflect.DeepEqual(r.calls[0].args, []string{"ls", "--json"}) {
		t.Fatal("ambiguous row translated paths or switched provider")
	}
}
