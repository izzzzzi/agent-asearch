package search

import (
	"fmt"
	"testing"
)

func BenchmarkReadFirstPageLinked(b *testing.B) {
	b.Setenv("ASEARCH_STATE_DIR", b.TempDir())
	const sid = "abcdef01"
	const query = "code by owner"
	rows := make([]Result, 1000)
	for i := range rows {
		rows[i] = Result{
			Seq: i + 1, Source: SourceCode,
			URL: fmt.Sprintf("https://github.com/owner/repo/blob/main/%d.go", i),
		}
	}
	sr := SearchResult{Query: query, Total: len(rows), Results: crossReference(rows, query)}
	if err := SaveResults(sid, &sr); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		page, total, err := ReadResults(sid, 1, 20)
		if err != nil || total != 1000 || len(page) != 20 || len(page[0].Related) != 999 {
			b.Fatalf("first page: len=%d total=%d err=%v", len(page), total, err)
		}
	}
}
