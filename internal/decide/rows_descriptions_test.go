package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"testing"
)

// QP22: a single record counts one row.
func TestSingleRecordRows(t *testing.T) {
	for _, row := range []struct {
		name, raw string
		n         int64
		status    RowStatus
	}{
		{"record", `{"record":{"id":0,"name":""}}`, 1, ""},
		{"empty", `{"record":{}}`, 0, ""},
		{"null", `{"record":null}`, 0, ""},
		{"array", `{"record":[1]}`, 0, "unreadable"},
		{"missing", `{}`, 0, "unreadable"},
	} {
		t.Run(row.name, func(t *testing.T) {
			n, s := CountRows([]byte(row.raw), false, subject.RowLocation{Format: "json", Pointer: "/record", SingleRecord: true})
			if n != row.n || s != row.status {
				t.Fatalf("got %d %s; want %d %s", n, s, row.n, row.status)
			}
		})
	}
}

// QP22: a tool's rows are read from the declared text item.
func TestNamedTextItemRows(t *testing.T) {
	raw := []byte(`{"content":[{"type":"image"},{"type":"text","text":"summary"},{"type":"text","text":"[1,2]"}]}`)
	for _, row := range []struct {
		name   string
		item   int
		n      int64
		status RowStatus
	}{
		{"selected", 1, 2, ""}, {"missing", 2, 0, "unreadable"},
	} {
		t.Run(row.name, func(t *testing.T) {
			n, s := CountToolRows(raw, false, subject.RowLocation{Format: "json", Source: "text", Item: &row.item})
			if n != row.n || s != row.status {
				t.Fatalf("got %d %s; want %d %s", n, s, row.n, row.status)
			}
		})
	}
}
