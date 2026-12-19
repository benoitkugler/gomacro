package httpapi

import (
	"go/types"
	"regexp"
	"strings"

	"github.com/benoitkugler/gomacro/analysis"
)

// pathParamRe matches Echo-style :name placeholders in a route URL.
var pathParamRe = regexp.MustCompile(`:([A-Za-z_][A-Za-z0-9_]*)`)

// extractPathParams returns the distinct path parameters of [url], in order
// of appearance. Echo path values are strings.
func extractPathParams(url string) []TypedParam {
	var out []TypedParam
	seen := make(map[string]bool)
	for _, match := range pathParamRe.FindAllStringSubmatch(url, -1) {
		name := match[1]
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, TypedParam{
			type_: types.Typ[types.String],
			Type:  analysis.String,
			Name:  name,
		})
	}
	return out
}

// ExpandPathParams replaces every :name placeholder in [url] with fn(name).
// It is shared by generators so none of them has to parse route URLs.
func ExpandPathParams(url string, fn func(name string) string) string {
	return pathParamRe.ReplaceAllStringFunc(url, func(match string) string {
		return fn(strings.TrimPrefix(match, ":"))
	})
}
