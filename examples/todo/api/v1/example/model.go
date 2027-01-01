package example

import "time"

// Example is the resource returned by this module.
// Replace it with your own domain model — the shape below only exists to show
// how DTOs, validation tags, and JSON output fit together.
type Example struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Note      string    `json:"note,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// CreateRequest is bound from the JSON body by request.BodyParser and checked
// by request.Validate, which runs go-playground/validator over these tags.
// A failing tag surfaces as apperror.ErrValidationError (HTTP 400).
type CreateRequest struct {
	Name string `json:"name" validate:"required,min=1,max=64"`
	Note string `json:"note" validate:"omitempty,max=256"`
}

// GetParams is bound from the path by request.ParamsParser.
type GetParams struct {
	ID string `param:"id" validate:"required"`
}
