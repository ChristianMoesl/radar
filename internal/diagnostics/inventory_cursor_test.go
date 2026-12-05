package diagnostics

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"radar/internal/protocol"
)

func nativeInventoryCursor(snapshot, offset string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(snapshot + ":" + offset))
}

func TestInventoryCanonicalCursorRejectsAliases(t *testing.T) {
	for _, section := range []string{"tasks", "workspaces", "source_refs", "bindings", "workspace_resources", "agents", "agent_schedules", "gc_plan", "integrations", "operations"} {
		t.Run(section, func(t *testing.T) {
			items := make([]protocol.DiagnosticItem, 12)
			for i := range items {
				items[i].ID = fmt.Sprintf("row-%02d", i)
			}
			q := protocol.DiagnosticsRequest{Section: section, Limit: 2}
			first, err := paginate(q, items, 7, true, "fixture_evidence")
			if err != nil {
				t.Fatal(err)
			}
			for _, value := range []string{"+0", "+1", "00", "01", "-0", "0002"} {
				t.Run("offset_"+value, func(t *testing.T) {
					q.Cursor = nativeInventoryCursor(first.Snapshot, value)
					if got, err := paginate(q, items, 7, true, "fixture_evidence"); err == nil || got.Schema != 0 {
						t.Fatal("noncanonical integer alias accepted")
					}
				})
			}
			canonical := nativeInventoryCursor(first.Snapshot, "10")
			alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
			last := strings.IndexByte(alphabet, canonical[len(canonical)-1])
			if last < 0 || last%16 != 0 {
				t.Fatal("fixture needs unused trailing base64 bits")
			}
			for name, token := range map[string]string{
				"leading_newline":      "\n" + canonical,
				"embedded_crlf":        canonical[:16] + "\r\n" + canonical[16:],
				"trailing_crlf":        canonical + "\r\n",
				"unused_trailing_bits": canonical[:len(canonical)-1] + string(alphabet[last+1]),
			} {
				t.Run(name, func(t *testing.T) {
					q.Cursor = token
					if got, err := paginate(q, items, 7, true, "fixture_evidence"); err == nil || got.Schema != 0 {
						t.Fatal("noncanonical base64url alias accepted")
					}
				})
			}
		})
	}
}

func TestInventoryCanonicalCursorPreservesNativePagesAndSanitizedFailures(t *testing.T) {
	items := make([]protocol.DiagnosticItem, 12)
	for i := range items {
		items[i].ID = fmt.Sprintf("row-%02d", i)
	}
	q := protocol.DiagnosticsRequest{Section: "tasks", Limit: 2}
	first, err := paginate(q, items, 7, true, "fixture_evidence")
	if err != nil {
		t.Fatal(err)
	}
	for _, offset := range []int{0, 1, 10, 12} {
		t.Run(strconv.Itoa(offset), func(t *testing.T) {
			q.Cursor = nativeInventoryCursor(first.Snapshot, strconv.Itoa(offset))
			got, err := paginate(q, items, 7, true, "fixture_evidence")
			end := min(offset+q.Limit, len(items))
			if err != nil || got.Snapshot != first.Snapshot || got.Total != len(items) || !got.ResourceRefreshPending || got.Complete != (end == len(items)) || !reflect.DeepEqual(got.Items, items[offset:end]) {
				t.Fatal("canonical native page changed", err)
			}
			if got.Complete {
				if got.NextCursor != "" {
					t.Fatal("terminal page gained continuation")
				}
			} else if got.NextCursor != nativeInventoryCursor(first.Snapshot, strconv.Itoa(end)) {
				t.Fatal("native continuation encoding changed")
			}
		})
	}
	for _, offset := range []string{"", "-1", "13", "1.0", "1e1", " 1", "1 ", "9007199254740992", "18446744073709551616", "1:0", "PRIVATE_CURSOR_SENTINEL"} {
		q.Cursor = nativeInventoryCursor(first.Snapshot, offset)
		if got, err := paginate(q, items, 7, true, "fixture_evidence"); err == nil || got.Schema != 0 || strings.Contains(err.Error(), "PRIVATE_CURSOR_SENTINEL") || strings.Contains(err.Error(), q.Cursor) {
			t.Fatal("invalid offset returned a page or private error")
		}
	}
	q.Cursor = nativeInventoryCursor(strings.Repeat("a", 64), "0")
	if got, err := paginate(q, items, 7, true, "fixture_evidence"); err == nil || got.Schema != 0 {
		t.Fatal("different snapshot accepted")
	}
	q.Cursor = ""
	empty, err := paginate(q, []protocol.DiagnosticItem{}, 7, true, "fixture_evidence")
	if err != nil {
		t.Fatal(err)
	}
	q.Cursor = nativeInventoryCursor(empty.Snapshot, "0")
	got, err := paginate(q, []protocol.DiagnosticItem{}, 7, true, "fixture_evidence")
	if err != nil || !got.Complete || len(got.Items) != 0 || got.NextCursor != "" || got.Snapshot != empty.Snapshot {
		t.Fatal("canonical empty zero-offset page changed", err)
	}
}

func TestInventoryCanonicalCursorNativeReadKeepsScopeStateAndPrivacy(t *testing.T) {
	store, _, path := fixture(t)
	store.SetTasks([]protocol.Task{task(path+"/one", "test:ABC-1"), task(path+"/two", "test:ABC-2"), task(path+"-other", "test:ABC-3")})
	q := protocol.DiagnosticsRequest{Section: "tasks", Workspace: path, Limit: 1}
	first, err := read(store, q, false)
	if err != nil || first.Total != 2 || first.Complete {
		t.Fatal("scoped fixture unavailable", err)
	}
	beforeRecords, beforeRefs, beforeRevision := store.InspectionSnapshot()
	q.Cursor = nativeInventoryCursor(first.Snapshot, "+1")
	if got, err := read(store, q, false); err == nil || got.Schema != 0 {
		t.Fatal("native read accepted offset alias")
	}
	q.Cursor = first.NextCursor
	second, err := read(store, q, false)
	if err != nil || !second.Complete || second.Total != 2 || len(second.Items) != 1 || second.Items[0].ID == first.Items[0].ID {
		t.Fatal("native continuation lost scoped retained evidence", err)
	}
	afterRecords, afterRefs, afterRevision := store.InspectionSnapshot()
	if beforeRevision != afterRevision || !reflect.DeepEqual(beforeRecords, afterRecords) || !reflect.DeepEqual(beforeRefs, afterRefs) {
		t.Fatal("cursor read changed retained state")
	}
	raw, err := json.Marshal(second)
	if err != nil || strings.Contains(string(raw), "private-") {
		t.Fatal("cursor read exposed private payload", err)
	}
}
