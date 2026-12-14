package validation_test

import (
	"errors"
	"fmt"

	"github.com/modra-framework/modra/validation"
)

func ExampleValidator_Validate() {
	validator := validation.New()
	type input struct {
		Name string `json:"name" validate:"required"`
	}
	err := validator.Validate(input{})
	var fieldErrors *validation.Errors
	if errors.As(err, &fieldErrors) {
		fmt.Println(fieldErrors.Has("name"))
	}
	// Output: true
}
