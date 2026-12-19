// Package typescript generates code for TS type definitions
// and http calls using the Axios library
package typescript

import (
	"fmt"
	"net/http"
	"strings"

	an "github.com/benoitkugler/gomacro/analysis"
	"github.com/benoitkugler/gomacro/analysis/httpapi"
	"github.com/benoitkugler/gomacro/generator"
)

func stringify(param httpapi.TypedParam, containerName string) string {
	var underlying *an.Basic
	switch t := param.Type.(type) {
	case *an.Basic:
		underlying = t
	case *an.Named:
		underlying = t.Underlying.(*an.Basic)
	default:
		fmt.Println(param.Type)
		panic("unsupported type")
	}

	switch underlying.Kind() {
	case an.BKFloat, an.BKInt:
		return fmt.Sprintf("String(%s[%q])", containerName, param.Name) // stringify
	case an.BKBool:
		return fmt.Sprintf("%s[%q] ? 'ok' : ''", containerName, param.Name) // stringify
	case an.BKString:
		return fmt.Sprintf("%s[%q]", containerName, param.Name) // no converter
	default:
		panic(an.ExhaustiveAnonymousTypeSwitch)
	}
}

// return arg: String(params[arg])
func asObjectKey(param httpapi.TypedParam) string {
	value := stringify(param, "params")
	return fmt.Sprintf("%q: %s", param.Name, value)
}

// returns true if the client API call has an argument
// for the body
func expectBodyParam(a httpapi.Endpoint) bool {
	return a.Method == http.MethodPost || a.Method == http.MethodPut
}

func hasBodyInput(a httpapi.Endpoint) bool {
	return a.Contract.InputBody != nil
}

func withFormData(a httpapi.Endpoint) bool {
	return !a.Contract.InputForm.IsZero()
}

func paramsType(params []httpapi.TypedParam) string {
	tmp := make([]string, len(params))
	for i, param := range params {
		tmp[i] = fmt.Sprintf("%q: %s", param.Name, typeName(param.Type)) // quote for names like "id-1"
	}
	return "{" + strings.Join(tmp, ", ") + "}"
}

// tsParamName converts a parameter name to a valid TypeScript identifier.
func tsParamName(name string) string {
	name = strings.ReplaceAll(name, "-", "_")
	if name != "" && name[0] >= '0' && name[0] <= '9' {
		return "p_" + name
	}
	return name
}

func pathParamsType(params []httpapi.TypedParam) string {
	tmp := make([]string, len(params))
	for i, param := range params {
		tmp[i] = tsParamName(param.Name) + ": " + typeName(param.Type)
	}
	return "{" + strings.Join(tmp, ", ") + "}"
}

func typeIn(a httpapi.Endpoint) string {
	if hasBodyInput(a) { // JSON mode
		out := "params: " + typeName(a.Contract.InputBody)
		if n := len(a.Contract.InputPathParams); n != 0 {
			out += ", pathParams: " + pathParamsType(a.Contract.InputPathParams)
		}
		return out
	}

	var chunks []string
	if withFormData(a) { // form data mode
		if vals := a.Contract.InputForm.ValueNames; len(vals) != 0 {
			chunks = append(chunks, "formParams: "+paramsType(vals))
		}
		if fi := a.Contract.InputForm.File; fi != "" {
			chunks = append(chunks, "file: File")
		}
		if a.Contract.InputForm.Files != "" {
			chunks = append(chunks, "files: File[]")
		}
		if json := a.Contract.InputForm.JSON; json.Name != "" {
			chunks = append(chunks, "formValue: "+typeName(json.Type))
		}
	}

	// params as query params
	if len(a.Contract.InputQueryParams) != 0 {
		chunks = append(chunks, "params: "+paramsType(a.Contract.InputQueryParams))
	}

	if len(a.Contract.InputPathParams) != 0 {
		chunks = append(chunks, "pathParams: "+pathParamsType(a.Contract.InputPathParams))
	}

	return strings.Join(chunks, ", ")
}

func hasNoReturn(a httpapi.Endpoint) bool { return a.Contract.Return == nil }

// assume a named type as return value
func typeOut(a httpapi.Endpoint) string {
	if a.Contract.IsReturnBlob {
		return "Blob"
	}
	if hasNoReturn(a) {
		return "never"
	}
	return typeName(a.Contract.Return)
}

func fullUrl(a httpapi.Endpoint) string {
	// escape characters that are special inside a template literal before
	// inserting our own ${pathParams.name} interpolations
	literal := strings.ReplaceAll(a.Url, `\`, `\\`)
	literal = strings.ReplaceAll(literal, "`", "\\`")
	literal = strings.ReplaceAll(literal, "${", `\${`)
	url := httpapi.ExpandPathParams(literal, func(name string) string {
		return "${pathParams." + tsParamName(name) + "}"
	})
	return "this.baseURL + `" + url + "`"
}

func convertTypedQueryParams(c httpapi.Contract) string {
	chunks := make([]string, len(c.InputQueryParams))
	for i, param := range c.InputQueryParams {
		chunks[i] = asObjectKey(param)
	}
	return "{ " + strings.Join(chunks, ", ") + " }"
}

func generateAxiosCall(a httpapi.Endpoint) string {
	callObjectItems := []string{
		"headers: this.getHeaders()",
	}
	if len(a.Contract.InputQueryParams) != 0 {
		callObjectItems = append(callObjectItems, fmt.Sprintf("params: %s", convertTypedQueryParams(a.Contract)))
	}
	if a.Contract.IsReturnBlob {
		callObjectItems = append(callObjectItems, "responseType: 'arraybuffer'")
	}
	callParams := fmt.Sprintf("{ %s }", strings.Join(callObjectItems, ", "))

	returnAssignment := ""
	if !hasNoReturn(a) {
		returnAssignment = fmt.Sprintf("const rep:AxiosResponse<%s> = ", typeOut(a))
	}

	methodLower := strings.ToLower(a.Method)

	if withFormData(a) { // add the creation of FormData
		form := "const formData = new FormData()\n"
		if fi := a.Contract.InputForm.File; fi != "" {
			form += fmt.Sprintf("formData.append(%q, file, file.name)\n", fi)
		}
		if files := a.Contract.InputForm.Files; files != "" {
			form += fmt.Sprintf("for (const file of files) {\nformData.append(%q, file, file.name)\n}\n", files)
		}
		for _, param := range a.Contract.InputForm.ValueNames {
			form += fmt.Sprintf("formData.append(%q, %s)\n", param.Name, stringify(param, "formParams"))
		}
		if param := a.Contract.InputForm.JSON; param.Name != "" {
			form += fmt.Sprintf("formData.append(%q, JSON.stringify(formValue))\n", param.Name)
		}
		return fmt.Sprintf("%s %s await Axios.%s(fullUrl, formData, %s)", form, returnAssignment, methodLower, callParams)
	} else if hasBodyInput(a) {
		return fmt.Sprintf("%s await Axios.%s(fullUrl, params, %s)", returnAssignment, methodLower, callParams)
	} else if !hasBodyInput(a) && expectBodyParam(a) {
		return fmt.Sprintf("%s await Axios.%s(fullUrl, null, %s)", returnAssignment, methodLower, callParams)
	} else {
		return fmt.Sprintf("%s await Axios.%s(fullUrl, %s)", returnAssignment, methodLower, callParams)
	}
}

func generateMethodJSONStream(a httpapi.Endpoint) string {
	body := ""
	if hasBodyInput(a) {
		body = "body: JSON.stringify(params),"
	}
	queryCode := ""
	if len(a.Contract.InputQueryParams) != 0 {
		queryCode = fmt.Sprintf(`+ "?" + new URLSearchParams(%s).toString()`, convertTypedQueryParams(a.Contract))
	}

	const template = `
	/** %[1]s return a streaming Response (JSON line format) */
	async %[1]s(%[2]s) {
		const fullUrl = %[3]s%[7]s;
		this.startRequest();
		try {
			const response = await fetch(fullUrl, {
				method: %[5]q,
				headers: {
					...this.getHeaders(),
					Accept: "application/json",
					"Content-Type": "application/json",
				},
			%[6]s
			});
			return response as JSONStreamResponse<%[4]s>;
		} catch (error) {
			this.handleError(error);
		}
	}
`
	return fmt.Sprintf(template,
		a.Contract.Name, typeIn(a), fullUrl(a), typeOut(a), a.Method, body, queryCode)
}

func generateMethod(a httpapi.Endpoint) string {
	if a.IsUrlOnly {
		return generateURL(a)
	}
	if a.Contract.IsReturnStream { // defer to special fetch syntax
		return generateMethodJSONStream(a)
	}
	const template = `
	/** %[1]s performs the request and handles the error */
	async %[1]s(%[2]s) {
		const fullUrl = %[3]s;
		this.startRequest();
		try {
			%[4]s;
			%[5]s
		} catch (error) {
			this.handleError(error);
		}
	}
	`
	fnName := a.Contract.Name
	in := typeIn(a)
	returnValue := "return rep.data;"
	if hasNoReturn(a) {
		returnValue = "return true;"
	} else if a.Contract.IsReturnBlob {
		returnValue = `
		const header = rep.headers["content-disposition"]
		const startIndex = header.indexOf("filename=") + 9; 
		const endIndex = header.length; 
		const filename = decodeURIComponent(header.substring(startIndex, endIndex));
		return { blob: rep.data, filename: filename};
		`
	}
	return fmt.Sprintf(template,
		fnName, in, fullUrl(a),
		generateAxiosCall(a), returnValue)
}

func renderTypes(s []httpapi.Endpoint) string {
	var (
		allTypes  []an.Type
		hasStream bool
	)
	for _, api := range s { // write top-level decl
		if ty := api.Contract.InputBody; ty != nil {
			allTypes = append(allTypes, ty)
		}
		if ty := api.Contract.Return; ty != nil {
			allTypes = append(allTypes, ty)
		}
		for _, qp := range api.Contract.InputQueryParams {
			allTypes = append(allTypes, qp.Type)
		}
		for _, pp := range api.Contract.InputPathParams {
			allTypes = append(allTypes, pp.Type)
		}
		if api.Contract.IsReturnStream {
			hasStream = true
		}
	}
	decls := generateTypes(allTypes)
	if hasStream {
		decls = append(decls, generator.Declaration{
			ID:       "__JSONStreamResponse_import",
			Content:  `import type { JSONStreamResponse } from "@/utils";`,
			Priority: true,
		})
	}
	return generator.WriteDeclarations(decls)
}

// GenerateAxios generate a TS class using Axios for calling the
// given http API description.
func GenerateAxios(api []httpapi.Endpoint) string {
	// generate the code required for all the endpoints
	typesCode := renderTypes(api)

	apiCalls := make([]string, len(api))
	for i, endpoint := range api {
		apiCalls[i] = generateMethod(endpoint)
	}

	return fmt.Sprintf(`
	// Code generated by gomacro/typescript/axios_api.go. DO NOT EDIT
	
	import type { AxiosResponse } from "axios";
	import Axios from "axios";

	%s

	/** AbstractAPI provides auto-generated API calls and should be used 
		as base class for an app controller.
	*/
	export abstract class AbstractAPI {
		constructor(protected baseURL: string, public authToken: string) {}

		abstract protected handleError(error: any): void

		abstract protected startRequest(): void

		getHeaders() {
			return { Authorization: "Bearer " + this.authToken }
		}

		%s
	}`, typesCode, strings.Join(apiCalls, "\n"))
}
