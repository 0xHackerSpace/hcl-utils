package cli

import (
	"fmt"
	"strings"
)

// choice is a flag value restricted to a fixed set of options.
type choice struct {
	value   string
	options []string
}

func newChoice(value string, options ...string) *choice {
	return &choice{value: value, options: options}
}

// newOptionalChoice is a choice that may be left unset, for a flag whose
// absence means "do not do this at all".
func newOptionalChoice(options ...string) *choice {
	return &choice{options: options}
}

func (c *choice) String() string { return c.value }

func (c *choice) Type() string { return "string" }

func (c *choice) Set(value string) error {
	for _, option := range c.options {
		if value == option {
			c.value = value
			return nil
		}
	}
	return fmt.Errorf("invalid choice: %q (choose from %s)", value, strings.Join(quoted(c.options), ", "))
}

func (c *choice) usage(description string) string {
	return fmt.Sprintf("%s (%s)", description, strings.Join(c.options, ", "))
}

func quoted(values []string) []string {
	out := make([]string, len(values))
	for index, value := range values {
		out[index] = fmt.Sprintf("%q", value)
	}
	return out
}
