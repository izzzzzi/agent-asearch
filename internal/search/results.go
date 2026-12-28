package search

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"os"
)

const rowsStart = ",\"results\":[\n"

func rowsEnd(data []byte) string {
	return fmt.Sprintf(`],"_crc32":"%08x"}`, crc32.ChecksumIEEE(data))
}

// Keep the SearchResult JSON readable by older versions. Encoder.Encode writes
// one compact JSON value per line, even with embedded newlines in metadata.
func marshalResults(result *SearchResult) ([]byte, error) {
	if result == nil || len(result.Results) == 0 {
		return json.Marshal(result)
	}
	header := *result
	header.Results = nil
	meta, err := json.Marshal(header)
	if err != nil {
		return nil, err
	}
	buf := bytes.NewBuffer(meta[:len(meta)-1])
	buf.WriteString(rowsStart)
	enc := json.NewEncoder(buf)
	for i := range result.Results {
		if i > 0 {
			buf.WriteByte(',')
		}
		if err := enc.Encode(&result.Results[i]); err != nil {
			return nil, err
		}
	}
	buf.WriteString(rowsEnd(buf.Bytes()))
	return buf.Bytes(), nil
}

func SaveResults(sid string, result *SearchResult) error {
	data, err := marshalResults(result)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(resultsDir(), 0700); err != nil {
		return err
	}
	return os.WriteFile(resultsPath(sid), data, 0600)
}

func loadResults(sid string) (SearchResult, [][]byte, error) {
	var sr SearchResult
	data, err := os.ReadFile(resultsPath(sid))
	if err != nil {
		return sr, nil, fmt.Errorf("results not found for session %s", sid)
	}
	// Only skip decoding unselected rows if the entire saved file is intact.
	// Older, edited or interrupted files still go through full typed validation.
	var rows [][]byte
	last := bytes.LastIndexByte(data, '\n')
	if last >= 0 && string(data[last+1:]) == rowsEnd(data[:last+1]) {
		if header, body, ok := bytes.Cut(data[:last], []byte(rowsStart)); ok {
			rows = bytes.Split(body, []byte("\n,"))
			data = append(header, '}')
		}
	}
	err = json.Unmarshal(data, &sr)
	return sr, rows, err
}

func ReadResults(sid string, seq, limit int) ([]Result, int, error) {
	sr, rows, err := loadResults(sid)
	if err != nil {
		return nil, 0, err
	}
	if limit < 0 {
		return nil, 0, fmt.Errorf("limit must not be negative")
	}
	start := max(1, seq) - 1
	n := len(sr.Results)
	if rows != nil {
		n = len(rows)
	}
	if start >= n {
		return nil, sr.Total, nil
	}
	end := start + min(limit, n-start)
	if rows == nil {
		return sr.Results[start:end], sr.Total, nil
	}
	page := make([]Result, end-start)
	for i, row := range rows[start:end] {
		if err := json.Unmarshal(row, &page[i]); err != nil {
			return nil, 0, err
		}
	}
	return page, sr.Total, nil
}

func FilterResults(sid string, source Source) ([]Result, int, error) {
	sr, rows, err := loadResults(sid)
	if err != nil {
		return nil, 0, err
	}
	if rows != nil {
		encoded, err := json.Marshal(source)
		if err != nil {
			return nil, 0, err
		}
		needle := append([]byte(`"source":`), encoded...)
		for _, row := range rows {
			if !bytes.Contains(row, needle) {
				continue
			}
			var r Result
			if err := json.Unmarshal(row, &r); err != nil {
				return nil, 0, err
			}
			sr.Results = append(sr.Results, r)
		}
	}
	// A nested raw_meta field can also match the source prefilter.
	filtered := sr.Results[:0]
	for _, r := range sr.Results {
		if r.Source == source {
			filtered = append(filtered, r)
		}
	}
	if len(filtered) == 0 {
		return nil, sr.Total, nil
	}
	return filtered, sr.Total, nil
}
