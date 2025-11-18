// Package consts provides constants for the tools package.
package consts

// Constants related to pagination.
const (
	// DefaultLimit is the default limit for tools which support offset-limit pagination.
	DefaultLimit = 20
	// DefaultOffset is the default offset for tools which support offset-limit pagination.
	DefaultOffset = 0
)

const (
	// PropertyTypeString is the property type for strings.
	PropertyTypeString = "string"
	// PropertyTypeNumber is the property type for numbers.
	PropertyTypeNumber = "number"
	// PropertyTypeInteger is the property type for integers.
	PropertyTypeInteger = "integer"
	// PropertyTypeObject is the property type for objects.
	PropertyTypeObject = "object"
	// PropertyTypeBoolean is the property type for booleans.
	PropertyTypeBoolean = "boolean"
)
