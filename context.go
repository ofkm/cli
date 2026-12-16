package cli

import (
	"fmt"
	"reflect"
)

// Context is passed to every command action and hook.
// It uses Go 1.27 generic methods for type-safe flag, positional argument,
// and shared state access.
type Context struct {
	CLI         *CLI
	Command     *Command
	UI          UI
	Flags       *FlagSet
	state       map[reflect.Type]any
	CommandPath []string
	Args        []string
	RawArgs     []string
}

// Flag returns the typed value of the named flag (or the zero value of T if unset).
func (c *Context) Flag[T any](name string) T {
	if c == nil || c.Flags == nil {
		var zero T
		return zero
	}
	v, _ := c.Flags.Value[T](name)
	return v
}

// Arg parses the positional argument at index into type T.
func (c *Context) Arg[T any](index int) (T, error) {
	var zero T
	if c == nil || index < 0 || index >= len(c.Args) {
		return zero, fmt.Errorf("missing argument at index %d", index)
	}
	return parseValue[T](c.Args[index])
}

// SetState stores a value in the context keyed by its concrete type.
func (c *Context) SetState(val any) {
	if val == nil {
		return
	}
	if c.state == nil {
		c.state = make(map[reflect.Type]any)
	}
	c.state[reflect.TypeOf(val)] = val
}

// State retrieves a typed value previously attached via CLI.State or c.SetState.
func (c *Context) State[T any]() (T, bool) {
	var zero T
	if c == nil || c.state == nil {
		return zero, false
	}
	t := reflect.TypeFor[T]()
	if v, ok := c.state[t]; ok {
		if tv, matched := v.(T); matched {
			return tv, true
		}
	}
	if t.Kind() == reflect.Interface {
		for _, v := range c.state {
			if tv, matched := v.(T); matched {
				return tv, true
			}
		}
	}
	return zero, false
}
