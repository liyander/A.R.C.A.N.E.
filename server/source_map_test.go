package server

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestScanSourceMapRecordsCodeAndInfrastructureEvidence(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "app.py"), []byte("@app.get(\"/health\")\ndef health():\n    return True\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docker-compose.yml"), []byte("services:\n  api:\n    image: example\n    depends_on:\n      - db\n  db:\n    image: postgres\n"), 0600); err != nil {
		t.Fatal(err)
	}
	records, edges, scanned, truncated := scanSourceMap(root)
	if scanned != 2 || truncated {
		t.Fatalf("scan = %d files, truncated %v", scanned, truncated)
	}
	want := map[string]bool{"route:GET /health:app.py:1": false, "function:health:app.py:2": false, "infrastructure:api:docker-compose.yml:2": false}
	fileMeasured := false
	for _, v := range records {
		if v.Kind == "file" && v.File == "app.py" && v.SizeBytes > 0 && v.LinesOfCode >= 3 {
			fileMeasured = true
		}
		key := v.Kind + ":" + v.Name + ":" + v.File + ":" + strconv.Itoa(v.Line)
		if _, ok := want[key]; ok {
			want[key] = true
		}
	}
	if !fileMeasured {
		t.Error("source file size and line count missing")
	}
	for key, found := range want {
		if !found {
			t.Errorf("missing %s", key)
		}
	}
	linked := false
	for _, edge := range edges {
		if edge.From == "GET /health" && edge.To == "health" && edge.Relation == "handled_by" {
			linked = true
		}
	}
	if !linked {
		t.Error("route was not linked to its handler")
	}
	depends := false
	for _, edge := range edges {
		if edge.From == "api" && edge.To == "db" && edge.Relation == "depends_on" {
			depends = true
		}
	}
	if !depends {
		t.Error("compose dependency was not linked")
	}
}
