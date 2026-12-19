package typescript

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/benoitkugler/gomacro/analysis"
	"github.com/benoitkugler/gomacro/analysis/httpapi"
	"github.com/benoitkugler/gomacro/generator"
)

func TestGenerate1(t *testing.T) {
	apis := []httpapi.Endpoint{
		{
			Url: "/samlskm/", Method: http.MethodPost, Contract: httpapi.Contract{
				Name:      "M1",
				InputBody: &analysis.Array{Elem: analysis.Bool, Len: 5},
				Return:    &analysis.Array{Elem: analysis.Int, Len: -1},
			},
		},
		{
			Url: "/samlskm/:param1", Method: http.MethodGet, Contract: httpapi.Contract{
				Name: "M2",
				InputQueryParams: []httpapi.TypedParam{
					{Name: "arg1", Type: analysis.String},
					{Name: "arg2", Type: analysis.Int},
					{Name: "arg2bis", Type: analysis.Float},
					{Name: "arg3", Type: analysis.Bool},
				},
				InputPathParams: []httpapi.TypedParam{
					{Name: "param1", Type: analysis.String},
				},
				Return: nil,
			},
		},
	}
	code := GenerateAxios(apis)
	fmt.Println(code)

	if !strings.Contains(code, "pathParams: {param1: string}") {
		t.Fatalf("path parameters not declared:\n%s", code)
	}
	if !strings.Contains(code, "${pathParams.param1}") {
		t.Fatalf("path parameter not interpolated into URL:\n%s", code)
	}
}

func TestGenerateMaps(t *testing.T) {
	api := httpapi.Endpoint{
		Url:    "/samlskm/",
		Method: http.MethodPost,
		Contract: httpapi.Contract{
			Name:      "M1",
			InputBody: &analysis.Array{Elem: analysis.Bool, Len: 5},
			Return:    &analysis.Map{Key: analysis.String, Elem: analysis.Int},
		},
	}
	fmt.Println(generateMethod(api))
}

func TestGenerateMultipleFileUpload(t *testing.T) {
	api := httpapi.Endpoint{
		Url:    "/upload",
		Method: http.MethodPost,
		Contract: httpapi.Contract{
			Name: "Upload",
			InputForm: httpapi.Form{
				Files: "documents",
			},
		},
	}
	code := generateMethod(api)
	if !strings.Contains(code, "Upload(files: File[])") {
		t.Fatalf("generated method does not accept a file array:\n%s", code)
	}
	if !strings.Contains(code, `for (const file of files) {
formData.append("documents", file, file.name)
}`) {
		t.Fatalf("generated method does not append each file under the field name:\n%s", code)
	}
}

func TestGenerateAxios(t *testing.T) {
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
	code := GenerateAxios(apis)

	outFile := "test/axios_api_gen.ts"
	err = os.WriteFile(outFile, []byte(code), os.ModePerm)
	if err != nil {
		t.Fatal(err)
	}

	var fmts generator.Formatters
	if err := fmts.FormatFile(generator.TypeScript, outFile); err != nil {
		t.Fatal(err)
	}
}

func TestGenerateTypes(t *testing.T) {
	source := "../../testutils/testsource/defs.go"
	pkg, err := analysis.LoadSource(source)
	if err != nil {
		t.Fatal(err)
	}
	an := analysis.NewAnalysisFromFile(pkg, source)

	var (
		decls []generator.Declaration
		cache = make(generator.Cache)
	)
	for _, ty := range an.Source {
		decls = append(decls, generate(an.Types[ty], cache)...)
	}
	out := generator.WriteDeclarations(decls)

	fn := "test/gen.ts"
	err = os.WriteFile(fn, []byte(out), os.ModePerm)
	if err != nil {
		t.Fatal(err)
	}

	var fmts generator.Formatters
	if err := fmts.FormatFile(generator.TypeScript, fn); err != nil {
		t.Fatal(err)
	}
}
