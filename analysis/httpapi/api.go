package httpapi

import (
	"go/types"
	"strings"

	"github.com/benoitkugler/gomacro/analysis"
)

// Endpoint describes one server endpoint
type Endpoint struct {
	Url       string
	Method    string // GET, POST, etc
	IsUrlOnly bool
	Group     string // group name from // group: <Name> comment
	Contract  Contract
}

type TypedParam struct {
	type_ types.Type // used during parsing
	Type  analysis.Type
	Name  string
}

func (tp *TypedParam) resolveType(an *analysis.Analysis) {
	tp.Type = an.Types[tp.type_]
}

// Contract describes the expected and returned
// types for one endpoint.
type Contract struct {
	Name string

	// field used during parsing
	inputT  types.Type
	returnT types.Type

	InputBody analysis.Type

	// Return may be nil
	Return analysis.Type

	InputForm        Form
	InputQueryParams []TypedParam
	InputPathParams  []TypedParam // :name placeholders in Endpoint.Url, in order

	IsReturnBlob bool // [Return] is a []byte, interpreted as a file

	IsReturnStream bool // JSON stream of type [Return]
}

type Form struct {
	File       string // empty means no file
	Files      string // empty means no multiple-file upload
	ValueNames []TypedParam
	JSON       TypedParam
}

func (f Form) IsZero() bool {
	return f.File == "" && f.Files == "" && len(f.ValueNames) == 0 && f.JSON.Name == ""
}

type specialComment uint8

const (
	_ specialComment = iota
	ignore
	urlOnly
	group
)

func newSpecialComment(comment string) (specialComment, string) {
	if strings.HasPrefix(comment, "group:") {
		return group, strings.TrimSpace(strings.TrimPrefix(comment, "group:"))
	}

	switch comment {
	case "":
		return 0, ""
	case "ignore":
		return ignore, ""
	case "url-only":
		return urlOnly, ""
	default:
		panic("invalid special comment " + comment)
	}
}
