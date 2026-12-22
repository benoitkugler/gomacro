// Package dart generates Dart code for HTTP API clients.
// It follows the logic of the TypeScript axios_api.go generator,
// adapted to use the Dart package:http library.
package dart

import (
	"fmt"
	"net/http"
	"strings"
	"unicode"

	an "github.com/benoitkugler/gomacro/analysis"
	"github.com/benoitkugler/gomacro/analysis/httpapi"
)

// underlyingBasic returns the basic type backing a parameter type.
func underlyingBasic(param httpapi.TypedParam) *an.Basic {
	switch t := param.Type.(type) {
	case *an.Basic:
		return t
	case *an.Named:
		if basic, ok := t.Underlying.(*an.Basic); ok {
			return basic
		}
	}
	panic(fmt.Sprintf("dart http api: unsupported parameter type %T", param.Type))
}

// stringify converts an expression holding a typed value to a Dart String
// expression suitable for a query parameter.
func stringify(param httpapi.TypedParam, expr string) string {
	switch underlyingBasic(param).Kind() {
	case an.BKFloat, an.BKInt:
		return expr + ".toString()"
	case an.BKBool:
		return expr + " ? 'true' : 'false'"
	case an.BKString:
		return expr
	default:
		panic(an.ExhaustiveAnonymousTypeSwitch)
	}
}

// expectBodyParam reports whether the HTTP method accepts a request body.
func expectBodyParam(a httpapi.Endpoint) bool {
	return a.Method == http.MethodPost || a.Method == http.MethodPut
}

func hasBodyInput(a httpapi.Endpoint) bool { return a.Contract.InputBody != nil }

// typeIn renders the named parameters of a method signature.
func typeIn(a httpapi.Endpoint) string {
	var chunks []string
	if hasBodyInput(a) { // JSON mode
		chunks = append(chunks, "required "+typeName(a.Contract.InputBody)+" params")
	}
	for _, qp := range a.Contract.InputQueryParams {
		chunks = append(chunks, "required "+typeName(qp.Type)+" "+dartParamName(qp.Name))
	}

	// path parameters
	for _, pp := range a.Contract.InputPathParams {
		chunks = append(chunks, "required String "+dartParamName(pp.Name))
	}

	if len(chunks) == 0 {
		return ""
	}
	return "{" + strings.Join(chunks, ", ") + "}"
}

func hasNoReturn(a httpapi.Endpoint) bool { return a.Contract.Return == nil }

func typeOut(a httpapi.Endpoint) string {
	if a.Contract.IsReturnBlob {
		return "Uint8List"
	}
	if hasNoReturn(a) {
		return "void"
	}
	return typeName(a.Contract.Return)
}

// fullUrl builds the Dart expression for the endpoint URL, interpolating
// both the base URL and the path parameters into a single string literal.
func fullUrl(a httpapi.Endpoint) string {
	// Escape characters that are special inside a Dart string literal before
	// expanding path params (which use :name syntax) into interpolations.
	url := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`).Replace(a.Url)
	url = httpapi.ExpandPathParams(url, func(name string) string {
		return "$" + dartParamName(name)
	})
	// Braces around _baseUrl keep it separate from the path, which may start
	// with an identifier character (e.g. "host/...").
	return `"$_baseUrl` + url + `"`
}

// queryParamsCode adds the typed query parameters to the request URI.
func queryParamsCode(a httpapi.Endpoint) string {
	if len(a.Contract.InputQueryParams) == 0 {
		return ""
	}
	chunks := make([]string, 0, len(a.Contract.InputQueryParams))
	for _, param := range a.Contract.InputQueryParams {
		chunks = append(chunks, fmt.Sprintf("%q: %s", param.Name,
			stringify(param, dartParamName(param.Name))))
	}
	return "uri = uri.replace(queryParameters: { " + strings.Join(chunks, ", ") + " });"
}

// sanitizeParamName converts a parameter name to a valid Dart identifier.
func sanitizeParamName(name string) string {
	result := make([]rune, 0, len(name))
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' {
			result = append(result, r)
		} else {
			result = append(result, '_')
		}
	}
	out := string(result)
	if out != "" && out[0] >= '0' && out[0] <= '9' {
		out = "p_" + out
	}
	switch out {
	case "class", "new", "import", "export", "library", "part", "typedef", "var", "final", "const", "void", "dynamic", "bool", "int", "double", "num", "String", "Future", "Stream", "File", "List", "Map", "Set", "default", "if", "else", "for", "while", "switch", "case", "break", "continue", "return", "try", "catch", "finally", "throw", "rethrow", "assert", "do", "in", "is", "as", "extends", "implements", "with", "on", "get", "set", "operator", "static", "external", "factory", "abstract", "covariant", "late", "required", "sealed", "base", "interface", "mixin", "extension":
		out = "p_" + out
	}
	return out
}

// splitCamel splits an identifier into words, honoring lower-to-upper
// transitions and acronym boundaries (GetURLValue -> Get, URL, Value).
func splitCamel(s string) []string {
	runes := []rune(s)
	if len(runes) == 0 {
		return nil
	}
	var out []string
	start := 0
	for i := 1; i < len(runes); i++ {
		prev, cur := runes[i-1], runes[i]
		boundary := unicode.IsLower(prev) && unicode.IsUpper(cur) ||
			unicode.IsUpper(prev) && unicode.IsUpper(cur) && i+1 < len(runes) && unicode.IsLower(runes[i+1])
		if boundary {
			out = append(out, string(runes[start:i]))
			start = i
		}
	}
	return append(out, string(runes[start:]))
}

// lowerCamelCase converts an identifier to lowerCamelCase, normalizing
// acronyms the way the Dart style guide recommends (URL -> Url, ID -> Id).
func lowerCamelCase(name string) string {
	parts := strings.FieldsFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	var words []string
	for _, part := range parts {
		words = append(words, splitCamel(part)...)
	}
	var b strings.Builder
	for i, word := range words {
		word = strings.ToLower(word)
		if i == 0 {
			b.WriteString(word)
		} else {
			b.WriteString(strings.ToUpper(word[:1]) + word[1:])
		}
	}
	if b.Len() == 0 {
		return "p"
	}
	return b.String()
}

// dartParamName returns a lowerCamelCase Dart identifier for a parameter,
// preserving the guards of sanitizeParamName (digits, reserved words).
func dartParamName(name string) string {
	return lowerCamelCase(sanitizeParamName(name))
}

// dartMethodName returns a lowerCamelCase Dart identifier for an endpoint method.
func dartMethodName(name string) string {
	return lowerCamelCase(sanitizeParamName(name))
}

// checkSupported rejects endpoint kinds not handled by this generator.
func checkSupported(a httpapi.Endpoint) {
	if !a.Contract.InputForm.IsZero() {
		panic(fmt.Sprintf("dart http api: endpoint %q uses form data, which is not supported", a.Contract.Name))
	}
	if a.Contract.IsReturnStream {
		panic(fmt.Sprintf("dart http api: endpoint %q returns a JSON stream, which is not supported", a.Contract.Name))
	}
}

// generateHttpCall returns the Dart statement performing the HTTP request.
// The response is always bound so it can be checked in every code path.
func generateHttpCall(a httpapi.Endpoint) string {
	callArgs := "headers: _getHeaders()"
	method := strings.ToLower(a.Method)

	// Only methods accepting a body can carry one; package:http top-level
	// helpers such as get/delete have no body parameter.
	if hasBodyInput(a) && expectBodyParam(a) {
		return fmt.Sprintf("final response = await http.%s(uri, %s, body: jsonEncode(params))", method, callArgs)
	}
	return fmt.Sprintf("final response = await http.%s(uri, %s)", method, callArgs)
}

func returnValue(a httpapi.Endpoint) string {
	if hasNoReturn(a) {
		return ""
	}
	if a.Contract.IsReturnBlob {
		return "return response.bodyBytes;"
	}
	return fmt.Sprintf("return %sFromJson(jsonDecode(response.body));", jsonID(a.Contract.Return))
}

func generateMethod(a httpapi.Endpoint) string {
	if a.IsUrlOnly {
		return generateURL(a)
	}
	const template = `
/// %[1]s performs the request and handles the error
@override
Future<%[2]s> %[1]s(%[3]s) async {
  var uri = Uri.parse(%[4]s);
  %[5]s
  %[6]s;
  _checkResponse(response);
  %[7]s
}
`
	return fmt.Sprintf(template,
		dartMethodName(a.Contract.Name), typeOut(a), typeIn(a), fullUrl(a),
		queryParamsCode(a), generateHttpCall(a), returnValue(a))
}

func generateURL(a httpapi.Endpoint) string {
	const template = `
/// %[1]s returns the URL for this endpoint 
@override
String %[1]s(%[2]s) {
  return %[3]s;
}
`
	return fmt.Sprintf(template, dartMethodName(a.Contract.Name), typeIn(a), fullUrl(a))
}

func generateAbstractMethod(a httpapi.Endpoint) string {
	name := dartMethodName(a.Contract.Name)
	if a.IsUrlOnly {
		return fmt.Sprintf("String %s(%s);", name, typeIn(a))
	}
	return fmt.Sprintf("Future<%s> %s(%s);", typeOut(a), name, typeIn(a))
}

// decodeJSONHelper decodes a response body, throwing a server-provided
// message when the body is a single "message" entry.
const decodeJSONHelper = `dynamic _decodeJson(String source) {
  final json = jsonDecode(source);
  if (json is Map<String, dynamic>) {
    if (json.length == 1 && json.containsKey("message")) {
      throw json["message"] as String;
    }
  }
  return json;
}`

// GenerateHttpApi generates Dart API client code using package:http.
// Endpoints are grouped by the // group: <Name> comment. All groups are
// emitted into one file; endpoints without a group use the default "Api"
// group. [typeImports] is a list of Dart import paths for the generated types.
func GenerateHttpApi(endpoints []httpapi.Endpoint, typeImports []string) string {
	groups := map[string][]httpapi.Endpoint{}
	var groupOrder []string
	needsTypedData := false
	for _, ep := range endpoints {
		checkSupported(ep)
		if ep.Contract.IsReturnBlob {
			needsTypedData = true
		}
		group := ep.Group
		if group == "" {
			group = "Api"
		}
		if _, ok := groups[group]; !ok {
			groupOrder = append(groupOrder, group)
		}
		groups[group] = append(groups[group], ep)
	}

	imports := []string{
		"import 'package:http/http.dart' as http;",
		"import 'dart:convert';",
	}
	if needsTypedData {
		imports = append(imports, "import 'dart:typed_data';")
	}
	for _, imp := range typeImports {
		imports = append(imports, fmt.Sprintf("import %s;", imp))
	}

	chunks := []string{
		"// Code generated by gomacro/generator/dart/http_api.go. DO NOT EDIT",
		strings.Join(imports, "\n"),
		decodeJSONHelper,
	}

	for _, group := range groupOrder {
		var abstractMethods []string
		var implMethods []string
		for _, ep := range groups[group] {
			abstractMethods = append(abstractMethods, generateAbstractMethod(ep))
			implMethods = append(implMethods, generateMethod(ep))
		}

		groupCode := fmt.Sprintf(`/// Abstract API for the %[1]s group.
abstract class %[1]sApi {
%[2]s
}

/// Concrete implementation of %[1]sApi using package:http.
class Server%[1]sApi implements %[1]sApi {
  final String _baseUrl;

  Server%[1]sApi({required String baseUrl}) : _baseUrl = baseUrl;

  Map<String, String> _getHeaders() {
    return {'Content-Type': 'application/json'};
  }

  void _checkResponse(http.Response response) {
    if (response.statusCode < 200 || response.statusCode >= 300) {
      try {
        _decodeJson(response.body);
      } on FormatException {
        // Not a JSON error body: keep the generic error below.
      }
      throw Exception('Request failed: ${response.statusCode}: ${response.body}');
    }
  }
%[3]s
}`, group, strings.Join(abstractMethods, "\n"), strings.Join(implMethods, "\n"))
		chunks = append(chunks, groupCode)
	}

	return strings.Join(chunks, "\n\n") + "\n"
}
