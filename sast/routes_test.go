package sast

import (
	"encoding/json"
	"strings"
	"testing"
)

func routesByPath(rs []Route) map[string]Route {
	m := map[string]Route{}
	for _, r := range rs {
		m[r.Method+" "+r.Path] = r
	}
	return m
}

func TestExtractRoutesFrameworks(t *testing.T) {
	cases := []struct {
		file, src string
		want      []string
	}{
		{"app.js", "app.get('/api/users/:id', h)\nrouter.post(\"/login\", h)\napp.all('/any', h)", []string{"GET /api/users/:id", "POST /login", " /any"}},
		{"views.py", "@app.route('/items/<int:item_id>', methods=['GET', 'POST'])\n@router.delete('/x')", []string{"GET /items/<int:item_id>", "POST /items/<int:item_id>", "DELETE /x"}},
		{"urls.py", "urlpatterns = [path('orders/<id>/', v), re_path(r'^a/$', v)]", []string{" /orders/<id>/"}},
		{"Ctl.java", "@RequestMapping(\"/api/orders\")\npublic class Ctl {\n  @GetMapping(\"/{id}\")\n  void a() {}\n  @PostMapping(value = \"/new\")\n  void b() {}\n}", []string{"GET /api/orders/{id}", "POST /api/orders/new"}},
		{"routes.php", "Route::get('/users/{id}', 'U@show');", []string{"GET /users/{id}"}},
		{"main.go", "mux.HandleFunc(\"GET /api/orders/{id}\", h)\nr.POST(\"/login\", h)", []string{"GET /api/orders/{id}", "POST /login"}},
		{"routes.rb", "  get '/health', to: 'h#i'", []string{"GET /health"}},
	}
	for _, c := range cases {
		got := routesByPath(ExtractRoutes(c.file, []byte(c.src)))
		for _, w := range c.want {
			if _, ok := got[w]; !ok {
				t.Errorf("%s: missing route %q, got %v", c.file, w, got)
			}
		}
	}
	if r := ExtractRoutes("notes.txt", []byte("app.get('/x')")); r != nil {
		t.Fatal("unknown extension must be ignored")
	}
	if r := ExtractRoutes("big.js", make([]byte, MaxSourceFileBytes+1)); r != nil {
		t.Fatal("oversized files must be skipped")
	}
}

func TestAssignRoute(t *testing.T) {
	routes := []Route{
		{Method: "GET", Path: "/api/a/{id}", File: "src/main/Ctl.java", Line: 10},
		{Method: "POST", Path: "/api/b", File: "src/main/Ctl.java", Line: 40},
		{Method: "GET", Path: "/only", File: "src/Single.java", Line: 5},
	}
	a, ok := AssignRoute("repo/src/main/Ctl.java", 25, routes)
	if !ok || a.Route != "/api/a/{id}" || a.Param != "id" {
		t.Fatalf("nearest preceding route: %+v ok=%v", a, ok)
	}
	if a, ok := AssignRoute("src/main/Ctl.java", 45, routes); !ok || a.Route != "/api/b" || a.Param != "" {
		t.Fatalf("second route: %+v ok=%v", a, ok)
	}
	if a, ok := AssignRoute("src/Single.java", 1, routes); !ok || a.Route != "/only" {
		t.Fatalf("single-route file above declaration: %+v ok=%v", a, ok)
	}
	if _, ok := AssignRoute("src/main/Ctl.java", 1, routes); ok {
		t.Fatal("ambiguous (two routes, finding above both) must not guess")
	}
	if _, ok := AssignRoute("other/File.java", 5, routes); ok {
		t.Fatal("unrelated file must not match")
	}
}

func TestPathParams(t *testing.T) {
	for in, want := range map[string]string{
		"/u/{id}": "id", "/u/:id": "id", "/u/<int:id>": "id", "/u/{id:[0-9]+}": "id", "/u/plain": "",
	} {
		got := PathParams(in)
		if (want == "" && len(got) != 0) || (want != "" && (len(got) != 1 || got[0] != want)) {
			t.Errorf("PathParams(%q)=%v want %q", in, got, want)
		}
	}
}

func TestSARIFExportRoundTrip(t *testing.T) {
	res, _ := ParseSARIF([]byte(sampleSARIF))
	data, err := BuildSARIF([]ExportItem{{ID: 5, Status: "confirmed", Result: res[0], Links: []ExportLink{{FindingID: 9, Status: "confirmed", Score: 100}}}})
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(data) || !strings.Contains(string(data), `"findingId": 9`) {
		t.Fatalf("export lacks correlation data: %s", data)
	}
	back, err := ParseSARIF(data)
	if err != nil || len(back) != 1 {
		t.Fatalf("round trip: %v %v", back, err)
	}
	b := back[0]
	if b.CWE != "CWE-89" || b.FilePath != res[0].FilePath || b.StartLine != 42 || b.RouteHint != res[0].RouteHint ||
		b.ParamHint != "id" || len(b.CodeTrace) != 2 || b.Severity != "high" {
		t.Fatalf("round trip lost data: %+v", b)
	}
}

func TestVerifyPrompt(t *testing.T) {
	p := VerifyPrompt(Result{Message: "Tainted SQL", CWE: "CWE-89", FilePath: "src/Dao.java", StartLine: 42,
		RouteHint: "/api/orders/{id}", ParamHint: "id", CodeTrace: []string{"a:1", "b:2"}})
	for _, want := range []string{"CWE-89", "src/Dao.java:42", "/api/orders/{id}", `"id"`, "a:1 -> b:2", "authorized scope", "record a finding"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt missing %q: %s", want, p)
		}
	}
}
