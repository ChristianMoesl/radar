package logging

import (
	"encoding/base64"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestDiagnosticLogsRejectNoncanonicalCursorAliases(t *testing.T) {
	const private = "PRIVATE native log details"
	text := strings.Repeat(private+"\n", 21)
	path := diagnosticLogFixture(t, text)
	first, err := DiagnosticLogs(LogQuery{Limit: 10})
	if err != nil || len(first.Entries) != 10 || first.PaginationComplete || first.NextCursor == "" {
		t.Fatal("initial log page unavailable", err)
	}
	canonical := func(offset string) string {
		return base64.RawURLEncoding.EncodeToString([]byte(first.Snapshot + ":" + offset))
	}
	if first.NextCursor != canonical("10") {
		t.Fatal("native continuation is not canonical")
	}
	// The two-digit offset leaves unused base64 bits. The permissive Go
	// decoder accepts a nonzero trailing bit as the exact same payload.
	alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	index := strings.IndexByte(alphabet, first.NextCursor[len(first.NextCursor)-1])
	if index < 0 || index&15 != 0 {
		t.Fatal("fixture does not have unused trailing bits")
	}
	unusedBits := first.NextCursor[:len(first.NextCursor)-1] + string(alphabet[index+1])
	decoded, err := base64.RawURLEncoding.DecodeString(unusedBits)
	if err != nil || string(decoded) != first.Snapshot+":10" {
		t.Fatal("fixture is not a decodable base64 alias")
	}
	for name, cursor := range map[string]string{
		"leading_newline":          "\n" + first.NextCursor,
		"embedded_newline":         first.NextCursor[:20] + "\n" + first.NextCursor[20:],
		"embedded_carriage_return": first.NextCursor[:20] + "\r" + first.NextCursor[20:],
		"trailing_crlf":            first.NextCursor + "\r\n",
		"unused_bits":              unusedBits,
		"positive_sign":            canonical("+10"),
		"leading_zero":             canonical("010"),
		"signed_zero":              canonical("-0"),
		"positive_zero":            canonical("+0"),
		"repeated_zero":            canonical("00"),
		"empty_offset":             canonical(""),
		"negative_offset":          canonical("-1"),
		"space_offset":             canonical(" 10"),
		"overflow":                 canonical(strings.Repeat("9", 40)),
		"out_of_window":            canonical("22"),
		"padded_base64":            first.NextCursor + "==",
	} {
		t.Run(name, func(t *testing.T) {
			page, err := DiagnosticLogs(LogQuery{Limit: 10, Cursor: cursor})
			if err == nil {
				t.Fatal("accepted noncanonical or invalid log continuation")
			}
			if !reflect.DeepEqual(page, LogPage{}) || strings.Contains(err.Error(), cursor) || strings.Contains(err.Error(), private) || strings.Contains(err.Error(), path) {
				t.Fatal("refused continuation exposed private input or page data")
			}
		})
	}
	for _, offset := range []int{0, 10, 20, 21} {
		t.Run("canonical_"+strconv.Itoa(offset), func(t *testing.T) {
			page, err := DiagnosticLogs(LogQuery{Limit: 10, Cursor: canonical(strconv.Itoa(offset))})
			count := min(10, 21-offset)
			if err != nil || page.Snapshot != first.Snapshot || page.Total != 21 || len(page.Entries) != count || page.PaginationComplete != (offset+count == 21) {
				t.Fatal("canonical continuation changed", err)
			}
			if offset == 0 && !reflect.DeepEqual(page, first) {
				t.Fatal("canonical zero offset changed the first page")
			}
			if page.PaginationComplete && page.NextCursor != "" {
				t.Fatal("terminal page gained a continuation")
			}
		})
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != text {
		t.Fatal("diagnostic pagination changed the native log", err)
	}
}
