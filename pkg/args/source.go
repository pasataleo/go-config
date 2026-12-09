package args

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/pasataleo/go-config/pkg/config"
	"github.com/pasataleo/go-errorsx/pkg/errorsx"
	"github.com/pasataleo/go-reflectx/pkg/reflectx"
)

const Key = "args"

var (
	_ config.Source   = (*Source)(nil)
	_ config.Finisher = (*Source)(nil)
)

type Source struct {
	values    []string
	unclaimed []string
}

type Arg struct {
	Path     string
	Name     string
	Type     reflect.Type
	Required bool
	Repeated bool
}

type progress struct {
	next int
}

const separator = "--"

func NewSource(values []string) *Source {
	source := &Source{values: withoutSeparator(values)}
	source.unclaimed = source.from(0)
	return source
}

func withoutSeparator(values []string) []string {
	at := slices.Index(values, separator)
	if at < 0 {
		return values
	}
	return slices.Concat(values[:at], values[at+1:])
}

func (s *Source) from(claimed int) []string {
	if claimed >= len(s.values) {
		return nil
	}
	return s.values[claimed:]
}

func (s *Source) Name() string {
	return "args"
}

func (s *Source) Find(_ *config.Config, path reflectx.Path, value reflect.Value, field reflect.StructField) (interface{}, error) {
	name, ok := field.Tag.Lookup("arg")
	if !ok {
		return nil, nil
	}
	_, required := field.Tag.Lookup("required")
	arg := Arg{
		Path:     path.String(),
		Name:     name,
		Type:     value.Type(),
		Required: required,
		Repeated: config.IsRepeated(value.Type()),
	}
	if !config.CanSetStrings(value.Type()) {
		return arg, errorsx.Annotate(errorsx.Newf(errorsx.Unknown, nil, "%q can't set from string", value.Type().String()), "path", path)
	}
	return arg, nil
}

func (s *Source) Assign(cfg *config.Config, path reflectx.Path, value reflect.Value, field reflect.StructField) (bool, error) {
	name, ok := field.Tag.Lookup("arg")
	if !ok {
		return false, nil
	}

	values := s.claim(stateOf(cfg), config.IsRepeated(field.Type))
	if len(values) == 0 {
		return false, nil
	}

	err := config.SetStrings(value, values)
	if err == nil {
		return true, nil
	}
	var errs error
	for _, err := range errorsx.Errors(err) {
		errs = errorsx.Append(errs, errorsx.Annotate(errorsx.Newf(config.InvalidValue, nil, "unable to read %s: %s", name, err), "path", path))
	}
	return true, errs
}

func (s *Source) Finish(cfg *config.Config) error {
	claimed := 0
	if state, ok := cfg.Data()[Key].(*progress); ok {
		claimed = state.next
	}
	s.unclaimed = s.from(claimed)
	return nil
}

func (s *Source) Unclaimed() []string {
	return s.unclaimed
}

func (s *Source) claim(state *progress, repeated bool) []string {
	start := min(state.next, len(s.values))
	if repeated {
		state.next = len(s.values)
		return s.values[start:]
	}
	state.next++
	return s.values[start:min(state.next, len(s.values))]
}

func stateOf(cfg *config.Config) *progress {
	state, ok := cfg.Data()[Key].(*progress)
	if !ok {
		state = new(progress)
		cfg.Data()[Key] = state
	}
	return state
}

func Find(v interface{}) []Arg {
	source := new(Source)
	cfg := config.New(source)
	var found []Arg
	err := reflectx.Walk(v, nil, func(path reflectx.Path, value reflect.Value, field reflect.StructField, _ interface{}) error {
		arg, err := source.Find(cfg, path, value, field)
		if arg != nil {
			found = append(found, arg.(Arg))
		}
		return err
	})
	if err != nil {
		panic(fmt.Sprintf("%-v", err))
	}
	if err := validate(found); err != nil {
		panic(err.Error())
	}
	return found
}

func validate(found []Arg) error {
	for i, arg := range found {
		if arg.Repeated && i < len(found)-1 {
			return fmt.Errorf("repeated argument %q must be the last argument, but %q follows it", arg.Name, found[i+1].Name)
		}
		if arg.Required && i > 0 && !found[i-1].Required {
			return fmt.Errorf("required argument %q follows optional argument %q", arg.Name, found[i-1].Name)
		}
	}
	return nil
}

func Assign(values []string, v interface{}) error {
	source := NewSource(values)
	err := config.Assign(source, v)
	if unclaimed := source.Unclaimed(); len(unclaimed) > 0 {
		err = errorsx.Append(err, tooMany(unclaimed))
	}
	return err
}

func tooMany(unclaimed []string) error {
	return errorsx.Newf(config.InvalidValue, nil, "too many arguments: %s", strings.Join(unclaimed, " "))
}
