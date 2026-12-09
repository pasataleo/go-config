package args

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/pasataleo/go-config/pkg/config"
	"github.com/pasataleo/go-errorsx/pkg/errorsx"
	"github.com/pasataleo/go-reflectx/pkg/reflectx"
)

var _ config.Source = (*Source)(nil)

type Source struct {
	values []string
}

type Arg struct {
	Path     string
	Index    int
	Name     string
	Type     reflect.Type
	Required bool
	Repeated bool
}

const separator = "--"

func NewSource(values []string) *Source {
	return &Source{values: withoutSeparator(values)}
}

func withoutSeparator(values []string) []string {
	at := slices.Index(values, separator)
	if at < 0 {
		return values
	}
	return slices.Concat(values[:at], values[at+1:])
}

func (s *Source) Name() string {
	return "args"
}

func (s *Source) Find(_ *config.Config, path reflectx.Path, value reflect.Value, field reflect.StructField) (interface{}, error) {
	t, ok, err := parseTag(field)
	if !ok {
		return nil, nil
	}
	if err != nil {
		return nil, errorsx.Annotate(err, "path", path)
	}
	_, required := field.Tag.Lookup("required")
	arg := Arg{
		Path:     path.String(),
		Index:    t.index,
		Name:     t.name,
		Type:     value.Type(),
		Required: required,
		Repeated: config.IsRepeated(value.Type()),
	}
	if !config.CanSetStrings(value.Type()) {
		return arg, errorsx.Annotate(errorsx.Newf(errorsx.Unknown, nil, "%q can't set from string", value.Type().String()), "path", path)
	}
	return arg, nil
}

func (s *Source) Assign(_ *config.Config, path reflectx.Path, value reflect.Value, field reflect.StructField) (bool, error) {
	t, ok, err := parseTag(field)
	if !ok {
		return false, nil
	}
	if err != nil {
		return false, errorsx.Annotate(err, "path", path)
	}

	values := s.at(t.index, config.IsRepeated(field.Type))
	if len(values) == 0 {
		return false, nil
	}

	err = config.SetStrings(value, values)
	if err == nil {
		return true, nil
	}
	var errs error
	for _, err := range errorsx.Errors(err) {
		errs = errorsx.Append(errs, errorsx.Annotate(errorsx.Newf(config.InvalidValue, nil, "unable to read %s: %s", t.name, err), "path", path))
	}
	return true, errs
}

func (s *Source) Validate(args []Arg) []string {
	taken := 0
	if len(args) > 0 {
		last := args[len(args)-1]
		if last.Repeated {
			return nil
		}
		taken = last.Index + 1
	}
	if taken >= len(s.values) {
		return nil
	}
	return s.values[taken:]
}

func (s *Source) at(index int, repeated bool) []string {
	if index >= len(s.values) {
		return nil
	}
	if repeated {
		return s.values[index:]
	}
	return s.values[index : index+1]
}

type tag struct {
	index int
	name  string
}

func parseTag(field reflect.StructField) (tag, bool, error) {
	value, ok := field.Tag.Lookup("arg")
	if !ok {
		return tag{}, false, nil
	}
	index, name, named := strings.Cut(value, ";")
	position, err := strconv.Atoi(index)
	if err != nil || position < 0 {
		return tag{}, true, errorsx.Newf(errorsx.Unknown, nil, "arg tag %q doesn't start with an index, such as \"0\" or \"0;name\"", value)
	}
	if !named {
		name = kebab(field.Name)
	}
	return tag{index: position, name: name}, true, nil
}

func kebab(name string) string {
	runes := []rune(name)
	var b strings.Builder
	for i, r := range runes {
		if i > 0 && unicode.IsUpper(r) && wordStarts(runes, i) {
			b.WriteRune('-')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

func wordStarts(runes []rune, i int) bool {
	previous := runes[i-1]
	if unicode.IsLower(previous) || unicode.IsDigit(previous) {
		return true
	}
	return unicode.IsUpper(previous) && i+1 < len(runes) && unicode.IsLower(runes[i+1])
}

func Find(v interface{}, sources ...config.AdditionalTargets) []Arg {
	found := findIn(v, "")
	index := 0
	for _, source := range sources {
		for _, target := range source.AdditionalTargets() {
			found = append(found, findIn(target, fmt.Sprintf("%d.", index))...)
			index++
		}
	}
	layout, err := layoutOf(found)
	if err != nil {
		panic(err.Error())
	}
	return layout
}

func findIn(v interface{}, prefix string) []Arg {
	source := new(Source)
	cfg := config.New(source)
	var found []Arg
	err := reflectx.Walk(v, nil, func(path reflectx.Path, value reflect.Value, field reflect.StructField, _ interface{}) error {
		arg, err := source.Find(cfg, path, value, field)
		if arg != nil {
			arg := arg.(Arg)
			arg.Path = prefix + arg.Path
			found = append(found, arg)
		}
		return err
	})
	if err != nil {
		panic(fmt.Sprintf("%-v", err))
	}
	return found
}

func layoutOf(found []Arg) ([]Arg, error) {
	slices.SortStableFunc(found, func(a, b Arg) int { return a.Index - b.Index })
	var layout []Arg
	for _, arg := range found {
		if len(layout) > 0 && layout[len(layout)-1].Index == arg.Index {
			previous := &layout[len(layout)-1]
			if previous.Name != arg.Name {
				return nil, fmt.Errorf("%s and %s both take argument %d, but name it %q and %q", previous.Path, arg.Path, arg.Index, previous.Name, arg.Name)
			}
			if previous.Repeated != arg.Repeated {
				return nil, fmt.Errorf("%s and %s both take argument %q, but only %s takes the arguments after it", previous.Path, arg.Path, arg.Name, repeatedOf(*previous, arg).Path)
			}
			previous.Required = previous.Required || arg.Required
			continue
		}
		layout = append(layout, arg)
	}
	for i, arg := range layout {
		if arg.Index != i {
			return nil, fmt.Errorf("argument %q takes index %d, but no argument takes index %d", arg.Name, arg.Index, i)
		}
		if arg.Repeated && i < len(layout)-1 {
			return nil, fmt.Errorf("repeated argument %q must be the last argument, but %q follows it", arg.Name, layout[i+1].Name)
		}
		if arg.Required && i > 0 && !layout[i-1].Required {
			return nil, fmt.Errorf("required argument %q follows optional argument %q", arg.Name, layout[i-1].Name)
		}
	}
	return layout, nil
}

func repeatedOf(a, b Arg) Arg {
	if a.Repeated {
		return a
	}
	return b
}

func Assign(values []string, v interface{}) error {
	source := NewSource(values)
	err := config.Assign(source, v)
	if unclaimed := source.Validate(Find(v)); len(unclaimed) > 0 {
		err = errorsx.Append(err, tooMany(unclaimed))
	}
	return err
}

func tooMany(unclaimed []string) error {
	return errorsx.Newf(config.InvalidValue, nil, "too many arguments: %s", strings.Join(unclaimed, " "))
}
