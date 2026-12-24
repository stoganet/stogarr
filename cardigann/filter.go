package cardigann

import "fmt"

// maxFilterValue is the longest value a filter may give. It fits a whole reply,
// because preprocessing filters run on the reply body.
const maxFilterValue = 16 << 20

// errFilterTooLarge is returned when a filter gives a value longer than maxFilterValue.
var errFilterTooLarge = fmt.Errorf("filter result larger than %d MiB", maxFilterValue>>20)

// filterStep runs one prepared filter on value. v holds the template values,
// for filters whose argument is a template.
type filterStep func(value string, v map[string]any) (string, error)

// filterChain is a field's filters, run in order.
type filterChain []filterStep

// run passes value through every step in order and stops at the first error.
func (c filterChain) run(value string, v map[string]any) (string, error) {
	for _, step := range c {
		var err error
		if value, err = step(value, v); err != nil {
			return "", err
		}
		if len(value) > maxFilterValue {
			return "", errFilterTooLarge
		}
	}
	return value, nil
}
