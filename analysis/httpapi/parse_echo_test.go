package httpapi

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/benoitkugler/gomacro/analysis"
)

func TestParse(t *testing.T) {
	fn := "test/routes.go"
	pack, err := analysis.LoadSource(fn)
	if err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(fn)
	if err != nil {
		t.Fatal(err)
	}

	ti := time.Now()
	apis := ParseEcho(pack, abs)
	fmt.Println("Resolved in ", time.Since(ti))
	if len(apis) != 19 {
		t.Fatalf("expected 19 endpoints, got %d", len(apis))
	}

	if apis[9].Contract.InputForm.JSON.type_ == nil {
		t.Fatal()
	}
	if apis[9].Contract.InputForm.JSON.Type == nil {
		t.Fatal()
	}
	if len(apis[9].Contract.InputForm.ValueNames) != 1 {
		t.Fatal()
	}
	if apis[9].Contract.InputForm.ValueNames[0].Type == nil {
		t.Fatal()
	}

	if len(apis[15].Contract.InputQueryParams) == 0 {
		t.Fatal("generic not supported")
	}

	if len(apis[16].Contract.InputQueryParams) != 1 {
		t.Fatal()
	}

	if apis[14].Group != "Users" || apis[15].Group != "Users" || apis[16].Group != "Users" {
		t.Fatal()
	}

	for i, want := range map[int]string{8: "param", 9: "class", 10: "default"} {
		params := apis[i].Contract.InputPathParams
		if len(params) != 1 || params[0].Name != want || params[0].Type == nil {
			t.Fatalf("endpoint %d: expected path param %q, got %+v", i, want, params)
		}
	}

	if !apis[17].Contract.IsReturnStream {
		t.Fatal()
	}
	if !apis[18].IsUrlOnly {
		t.Fatal()
	}
	if apis[11].Contract.InputForm.Files != "documents" {
		t.Fatalf("expected multiple-file field to be parsed, got %q", apis[11].Contract.InputForm.Files)
	}
}

func TestParseWithAnalysis(t *testing.T) {
	fn := "test/routes.go"
	pack, err := analysis.LoadSource(fn)
	if err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(fn)
	if err != nil {
		t.Fatal(err)
	}

	apis, apiAnalysis := ParseEchoWithAnalysis(pack, abs)
	if apiAnalysis == nil || len(apiAnalysis.Types) == 0 {
		t.Fatal("no analysis returned for the endpoint types")
	}
	for _, ep := range apis {
		if ep.Contract.Return == nil {
			continue
		}
		goType := ep.Contract.Return.Type()
		if _, ok := apiAnalysis.Types[goType]; !ok {
			t.Fatalf("analysis does not contain return type %s", goType)
		}
		return
	}
	t.Fatal("no endpoint with a return type")
}
