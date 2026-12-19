package typescript

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/benoitkugler/gomacro/analysis"
	"github.com/benoitkugler/gomacro/analysis/httpapi"
	"github.com/benoitkugler/gomacro/generator"
)

func Test(t *testing.T) {
	fn := "../../analysis/httpapi/test/routes.go"
	pack, err := analysis.LoadSource(fn)
	if err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(fn)
	if err != nil {
		t.Fatal(err)
	}

	apis := httpapi.ParseEcho(pack, abs)
	code := GenerateURLs(apis)
	err = os.WriteFile("test/urls_gen.ts", []byte(code), os.ModePerm)
	if err != nil {
		t.Fatal(err)
	}
	var fmts generator.Formatters
	if err := fmts.FormatFile(generator.TypeScript, "test/urls_gen.ts"); err != nil {
		t.Fatal(err)
	}
}

func TestGenerateURLWithPathParams(t *testing.T) {
	api := httpapi.Endpoint{
		Url:    "/users/:id",
		Method: http.MethodGet,
		Contract: httpapi.Contract{
			Name: "GetUser",
			InputPathParams: []httpapi.TypedParam{
				{Name: "id", Type: analysis.String},
			},
		},
	}
	code := generateURL(api)
	if !strings.Contains(code, "pathParams: {id: string}") {
		t.Fatalf("path parameters not declared:\n%s", code)
	}
	if !strings.Contains(code, "${pathParams.id}") {
		t.Fatalf("path parameter not interpolated into URL:\n%s", code)
	}
}
