package httpserver

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"

	echov5 "github.com/labstack/echo/v5"
)

// jsonSerializer backs Echo's JSON handling with encoding/json/v2, new in
// Go 1.27.
//
// Echo's DefaultJSONSerializer uses encoding/json, whose decoder silently
// accepts two things an API should not:
//
//   - duplicate object members — {"role":"user","role":"admin"} decodes to the
//     last one, so a proxy or validator that read the first sees a different
//     document than the service does
//   - invalid UTF-8 — replaced with U+FFFD rather than rejected
//
// v2 rejects both by default. That is the reason to opt in explicitly; the
// speedup is incidental, since Go 1.27 already reimplements v1 on top of v2.
//
// Note this changes the contract for clients that were relying on the lax
// behaviour: such requests now get a 400 instead of being silently coerced.
type jsonSerializer struct{}

var _ echov5.JSONSerializer = (*jsonSerializer)(nil)

// Serialize writes target as JSON to the response.
func (jsonSerializer) Serialize(c *echov5.Context, target any, indent string) error {
	if indent != "" {
		return json.MarshalWrite(c.Response(), target, jsontext.WithIndent(indent))
	}
	return json.MarshalWrite(c.Response(), target)
}

// Deserialize decodes the request body into target.
//
// Wrapping in echo.ErrBadRequest keeps malformed bodies a 400: response.ParseError
// resolves it through echo.StatusCode. Without the wrap a syntax error would
// fall through to the 500 catch-all.
func (jsonSerializer) Deserialize(c *echov5.Context, target any) error {
	if err := json.UnmarshalRead(c.Request().Body, target); err != nil {
		return echov5.ErrBadRequest.Wrap(err)
	}
	return nil
}
