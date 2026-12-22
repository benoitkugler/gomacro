package dart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/benoitkugler/gomacro/analysis"
	"github.com/benoitkugler/gomacro/analysis/httpapi"
	"github.com/benoitkugler/gomacro/generator"
)

func expectPanic(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected generation to panic")
		}
	}()
	fn()
}

func TestGenerateHttpApiSimple(t *testing.T) {
	apis := []httpapi.Endpoint{
		{
			Url:    "/users/",
			Method: "POST",
			Group:  "Users",
			Contract: httpapi.Contract{
				Name:      "CreateUser",
				InputBody: &analysis.Array{Elem: analysis.String, Len: -1},
				Return:    &analysis.Array{Elem: analysis.Int, Len: -1},
			},
		},
		{
			Url:    "/users/:id",
			Method: "GET",
			Group:  "Users",
			Contract: httpapi.Contract{
				Name: "GetUser",
				InputQueryParams: []httpapi.TypedParam{
					{Name: "verbose", Type: analysis.Bool},
				},
				InputPathParams: []httpapi.TypedParam{
					{Name: "id", Type: analysis.String},
				},
				Return: &analysis.Array{Elem: analysis.String, Len: -1},
			},
		},
		{
			Url:    "/health",
			Method: "GET",
			Group:  "System",
			Contract: httpapi.Contract{
				Name:   "HealthCheck",
				Return: nil,
			},
		},
	}

	code := GenerateHttpApi(apis, nil)

	// check for groups
	for _, class := range []string{
		"class UsersApi", "class ServerUsersApi",
		"class SystemApi", "class ServerSystemApi",
	} {
		if !strings.Contains(code, class) {
			t.Fatalf("missing %s:\n%s", class, code)
		}
	}

	// check for methods
	for _, method := range []string{
		"Future<List<int>> createUser(",
		"Future<List<String>> getUser(",
		"Future<void> healthCheck(",
	} {
		if !strings.Contains(code, method) {
			t.Fatalf("missing %s:\n%s", method, code)
		}
	}

	// check for http usage
	if !strings.Contains(code, "http.post") {
		t.Fatalf("missing http.post:\n%s", code)
	}
	if !strings.Contains(code, "http.get") {
		t.Fatalf("missing http.get:\n%s", code)
	}

	// the response must always be bound, including for void endpoints
	if strings.Contains(code, "\n  await http.get(uri, headers: _getHeaders());") {
		t.Fatalf("void endpoint did not bind response:\n%s", code)
	}

	// path and query parameters must be present in both class signatures
	if !strings.Contains(code, "required String id") {
		t.Fatalf("missing path parameter id:\n%s", code)
	}
	if !strings.Contains(code, "required bool verbose") {
		t.Fatalf("missing query parameter verbose:\n%s", code)
	}
	if !strings.Contains(code, `queryParameters: { "verbose": verbose ? 'true' : 'false' }`) {
		t.Fatalf("query parameter not added to URI:\n%s", code)
	}

	// no generic auth parameter: credentials are explicit route parameters
	for _, unwanted := range []string{
		"required Map<String, String> auth", "_auth", "..._auth",
	} {
		if strings.Contains(code, unwanted) {
			t.Fatalf("unexpected generic auth %q:\n%s", unwanted, code)
		}
	}
	if !strings.Contains(code, "_getHeaders()") {
		t.Fatalf("missing _getHeaders method:\n%s", code)
	}
	// baseUrl and headers are implementation details, not part of the API.
	for _, declaration := range []string{
		"  String get baseUrl;",
		"  Map<String, String> getHeaders();",
		"String get baseUrl =>",
	} {
		if strings.Contains(code, declaration) {
			t.Fatalf("unexpected public declaration %q:\n%s", declaration, code)
		}
	}
}

func TestDartNamingConvention(t *testing.T) {
	apis := []httpapi.Endpoint{
		{
			Url:    "/users/:user_id",
			Method: "GET",
			Group:  "Users",
			Contract: httpapi.Contract{
				Name: "GetUserByID",
				InputQueryParams: []httpapi.TypedParam{
					{Name: "param-name", Type: analysis.String},
					{Name: "my_bool", Type: analysis.Bool},
				},
				InputPathParams: []httpapi.TypedParam{
					{Name: "user_id", Type: analysis.String},
				},
				Return: analysis.String,
			},
		},
	}
	code := GenerateHttpApi(apis, nil)

	for _, want := range []string{
		"Future<String> getUserById(",
		"required String userId",
		"required String paramName",
		"required bool myBool",
		"\"$_baseUrl/users/$userId\"",
		`"param-name": paramName`,
		`"my_bool": myBool ? 'true' : 'false'`,
	} {
		if !strings.Contains(code, want) {
			t.Fatalf("missing %q:\n%s", want, code)
		}
	}
	for _, unwanted := range []string{
		"GetUserByID(", "param_name", "user_id}", "_baseUrl + ",
	} {
		if strings.Contains(code, unwanted) {
			t.Fatalf("unexpected non-camelCase identifier %q:\n%s", unwanted, code)
		}
	}
}

func TestGenerateHttpApiNoGroup(t *testing.T) {
	apis := []httpapi.Endpoint{
		{
			Url:    "/ping",
			Method: "GET",
			Contract: httpapi.Contract{
				Name:   "Ping",
				Return: nil,
			},
		},
	}

	code := GenerateHttpApi(apis, nil)
	// endpoints without group go to default "Api" group
	if !strings.Contains(code, "class ApiApi") {
		t.Fatalf("missing default ApiApi class:\n%s", code)
	}
}

func TestGenerateHttpApiWithImports(t *testing.T) {
	apis := []httpapi.Endpoint{
		{
			Url:    "/items/",
			Method: "GET",
			Group:  "Items",
			Contract: httpapi.Contract{
				Name:   "ListItems",
				Return: &analysis.Array{Elem: analysis.String, Len: -1},
			},
		},
	}

	code := GenerateHttpApi(apis, []string{"'types.dart'", "'models.dart'"})

	for _, imp := range []string{
		"import 'types.dart';",
		"import 'models.dart';",
		"import 'package:http/http.dart' as http;",
		"import 'dart:convert';",
	} {
		if !strings.Contains(code, imp) {
			t.Fatalf("missing %s:\n%s", imp, code)
		}
	}
}

func TestGenerateHttpApiFullRoutes(t *testing.T) {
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

	// form data and streams are not supported by this generator
	supported := make([]httpapi.Endpoint, 0, len(apis))
	for _, ep := range apis {
		if ep.Contract.IsReturnStream || !ep.Contract.InputForm.IsZero() {
			continue
		}
		supported = append(supported, ep)
	}
	code := GenerateHttpApi(supported, nil)

	if !strings.Contains(code, "class UsersApi") {
		t.Fatalf("missing group UsersApi:\n%s", code)
	}

	// write output for inspection
	err = os.WriteFile("test/http_api_gen.dart", []byte(code), os.ModePerm)
	if err != nil {
		t.Fatal(err)
	}

	var fmts generator.Formatters
	if err := fmts.FormatFile(generator.Dart, "test/http_api_gen.dart"); err != nil {
		t.Fatal(err)
	}
}

func TestHttpApiImports(t *testing.T) {
	fn := "../../analysis/httpapi/test/routes.go"
	pack, err := analysis.LoadSource(fn)
	if err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(fn)
	if err != nil {
		t.Fatal(err)
	}
	apis, apiAnalysis := httpapi.ParseEchoWithAnalysis(pack, abs)
	rootDir, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}

	imports := HttpApiImports(apis, apiAnalysis, rootDir, "http_api_gen.dart")
	if len(imports) == 0 {
		t.Fatal("no imports derived from endpoint types")
	}
	want := map[string]bool{
		"predefined.dart":                    false,
		"gomacro_analysis_httpapi_test.dart": false,
	}
	for _, imp := range imports {
		file := strings.Trim(imp, "'")
		if file == "http_api_gen.dart" {
			t.Fatal("API file imported itself")
		}
		if _, ok := want[file]; ok {
			want[file] = true
		}
	}
	for imp, found := range want {
		if !found {
			t.Fatalf("missing import %q in %v", imp, imports)
		}
	}

	supported := make([]httpapi.Endpoint, 0, len(apis))
	for _, ep := range apis {
		if ep.Contract.IsReturnStream || !ep.Contract.InputForm.IsZero() {
			continue
		}
		supported = append(supported, ep)
	}
	code := GenerateHttpApi(supported, imports)
	for imp := range want {
		if !strings.Contains(code, "import '"+imp+"';") {
			t.Fatalf("generated code missing import %q:\n%s", imp, code)
		}
	}
}

func TestGenerateHttpApiBlob(t *testing.T) {
	apis := []httpapi.Endpoint{
		{
			Url:    "/download",
			Method: "GET",
			Group:  "Files",
			Contract: httpapi.Contract{
				Name:         "Download",
				Return:       &analysis.Array{Elem: analysis.Int, Len: -1},
				IsReturnBlob: true,
			},
		},
	}

	code := GenerateHttpApi(apis, nil)
	if !strings.Contains(code, "Uint8List") {
		t.Fatalf("missing Uint8List return type:\n%s", code)
	}
	if !strings.Contains(code, "response.bodyBytes") {
		t.Fatalf("missing bodyBytes access:\n%s", code)
	}
	if !strings.Contains(code, "import 'dart:typed_data';") {
		t.Fatalf("missing typed_data import:\n%s", code)
	}
}

func TestGenerateHttpApiUnsupportedFormData(t *testing.T) {
	apis := []httpapi.Endpoint{
		{
			Url:    "/upload",
			Method: "POST",
			Contract: httpapi.Contract{
				Name: "Upload",
				InputForm: httpapi.Form{
					ValueNames: []httpapi.TypedParam{{Name: "name", Type: analysis.String}},
				},
			},
		},
	}
	expectPanic(t, func() { GenerateHttpApi(apis, nil) })
}

func TestGenerateHttpApiUnsupportedStream(t *testing.T) {
	apis := []httpapi.Endpoint{
		{
			Url:    "/stream",
			Method: "GET",
			Contract: httpapi.Contract{
				Name:           "StreamData",
				Return:         &analysis.Array{Elem: analysis.String, Len: -1},
				IsReturnStream: true,
			},
		},
	}
	expectPanic(t, func() { GenerateHttpApi(apis, nil) })
}

func TestGenerateHttpApiNoBodyOnGet(t *testing.T) {
	apis := []httpapi.Endpoint{
		{
			Url:    "/get-with-input",
			Method: "GET",
			Contract: httpapi.Contract{
				Name:      "GetWithInput",
				InputBody: analysis.String,
				Return:    analysis.String,
			},
		},
	}
	code := GenerateHttpApi(apis, nil)
	if strings.Contains(code, "http.get(uri, headers: _getHeaders(), body:") {
		t.Fatalf("GET must not carry a body:\n%s", code)
	}
	if !strings.Contains(code, "final response = await http.get(uri, headers: _getHeaders())") {
		t.Fatalf("missing GET call:\n%s", code)
	}
}

func TestDartServerErrorHandling(t *testing.T) {
	apis := []httpapi.Endpoint{
		{
			Url:    "/json",
			Method: "GET",
			Contract: httpapi.Contract{
				Name:   "GetJSON",
				Return: analysis.String,
			},
		},
	}
	code := GenerateHttpApi(apis, nil)

	for _, want := range []string{
		`dynamic _decodeJson(String source) {`,
		`if (json.length == 1 && json.containsKey("message")) {`,
		`throw json["message"] as String;`,
		`_decodeJson(response.body);`,
		`} on FormatException {`,
		`return stringFromJson(jsonDecode(response.body));`,
	} {
		if !strings.Contains(code, want) {
			t.Fatalf("missing %q:\n%s", want, code)
		}
	}
}
