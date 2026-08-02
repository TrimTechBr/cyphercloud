package core

import (
	"strings"

	"github.com/AvitalTamir/jsonpath"
)

// fixCompiledPath fixes escape characters in the query.
func fixCompiledPath(compiledPath *jsonpath.Compiled) *jsonpath.Compiled {
	i := 0
	for i < len(compiledPath.Steps) {
		step := compiledPath.Steps[i]
		if strings.HasSuffix(step.Key, "\\") && i+1 < len(compiledPath.Steps) {
			nextStep := compiledPath.Steps[i+1]
			step.Key = step.Key[:len(step.Key)-1] + "." + nextStep.Key
			compiledPath.Steps[i] = step
			compiledPath.Steps = append(compiledPath.Steps[:i+1], compiledPath.Steps[i+2:]...)
		} else {
			i++
		}
	}
	return compiledPath
}

// JsonPathCompileAndLookup compiles the given query, fixes escape characters in the query and executes
// the query to return the value of the query.
func JsonPathCompileAndLookup(resource interface{}, query string) (interface{}, error) {
	pathA, err := jsonpath.Compile(query)
	if err != nil {
		return nil, err
	}
	queriedValue, err := fixCompiledPath(pathA).Lookup(resource)
	if err != nil {
		return nil, err
	}
	return queriedValue, nil
}
