package flags

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/pasataleo/go-config/pkg/config"
	"github.com/pasataleo/go-config/pkg/didyoumean"
	"github.com/pasataleo/go-errorsx/pkg/errorsx"
	"github.com/pasataleo/go-reflectx/pkg/reflectx"
)

var (
	_ config.Source      = (*Source)(nil)
	_ config.FindChecker = (*Source)(nil)
)

type Source struct {
	values map[string][]string
}

type Flag struct {
	Name string
	Type reflect.Type
}

func NewSource(values map[string][]string) *Source {
	return &Source{values: values}
}

func (s *Source) Name() string {
	return "flags"
}

func (s *Source) Find(_ *config.Config, path reflectx.Path, value reflect.Value, field reflect.StructField) (interface{}, error) {
	tag, ok := field.Tag.Lookup("flag")
	if !ok {
		return nil, nil
	}
	if !config.CanSetStrings(value.Type()) {
		return Flag{
			Name: tag,
			Type: value.Type(),
		}, errorsx.Annotate(errorsx.Newf(errorsx.Unknown, nil, "%q can't set from string", value.Type().String()), "path", path)
	}
	return Flag{
		Name: tag,
		Type: value.Type(),
	}, nil
}

func (s *Source) Assign(_ *config.Config, path reflectx.Path, value reflect.Value, field reflect.StructField) (bool, error) {
	tag, ok := field.Tag.Lookup("flag")
	if !ok {
		return false, nil
	}

	vals := s.values[tag]
	negVals := s.values["no-"+tag]

	// Nothing is unpacked until a flag is going to set the field: unpacking
	// allocates a nil pointer, and a field no flag was given for has to stay
	// as it was, so that the sources after this one - defaults, required -
	// still see it unset. The type says whether --no-<flag> applies.
	if reflectx.UnpackType(field.Type).Kind() == reflect.Bool && len(negVals) > 0 {
		if len(vals) > 0 {
			return true, errorsx.Annotate(errorsx.Newf(config.InvalidValue, nil, "cannot set both --%s and --no-%s", tag, tag), "path", path)
		}
		if slices.ContainsFunc(negVals, isGiven) {
			return true, errorsx.Annotate(errorsx.Newf(config.InvalidValue, nil, "--no-%s takes no value", tag), "path", path)
		}
		reflectx.Unpack(value).SetBool(false)
		return true, nil
	}

	if len(vals) == 0 {
		return false, nil
	}

	err := config.SetStrings(value, vals, reflectx.EmptyStringIsTrue())
	if err == nil {
		return true, nil
	}
	var errs error
	for _, err := range errorsx.Errors(err) {
		errs = errorsx.Append(errs, errorsx.Annotate(errorsx.Newf(config.InvalidValue, nil, "unable to read --%s: %s", tag, err), "path", path))
	}
	return true, errs
}

func (s *Source) Validate(flags map[string]Flag) map[string]string {
	availableFlags := make(map[string]reflect.Type, len(flags))
	for _, v := range flags {
		availableFlags[v.Name] = v.Type
	}

	missingFlags := make(map[string]string)
	for k := range s.values {
		if _, ok := availableFlags[k]; !ok {
			if k, ok := strings.CutPrefix(k, "no-"); ok {
				if t, ok := availableFlags[k]; ok && reflectx.UnpackType(t).Kind() == reflect.Bool {
					// then this matched a `no-` for a boolean.
					continue
				}
			}

			missingFlags[k] = didyoumean.Suggest(k, maps.Keys(availableFlags))
		}
	}
	return missingFlags
}

// Find returns a map from field path to the flag name that would be used to
// populate it, based on the "flag" struct tag.
// It also finds them in every struct the sources bring along, as config.Find
// does.
func Find(v interface{}, sources ...config.AdditionalTargets) map[string]Flag {
	found := config.Find(new(Source), v, sources...)
	f := make(map[string]Flag, len(found))
	for k, v := range found {
		f[k] = v.(Flag)
	}
	return f
}

// CheckFound rejects fields that share a flag but disagree on whether it is a
// boolean, since that decides whether Parse reads the argument after it.
func (s *Source) CheckFound(found map[string]interface{}) error {
	first := make(map[string]string)
	for _, path := range slices.Sorted(maps.Keys(found)) {
		flag := found[path].(Flag)
		other, seen := first[flag.Name]
		if !seen {
			first[flag.Name] = path
			continue
		}
		if isBoolean(found[other].(Flag)) != isBoolean(flag) {
			boolean := other
			if isBoolean(flag) {
				boolean = path
			}
			return fmt.Errorf("%s and %s both read --%s, but only %s is a boolean", other, path, flag.Name, boolean)
		}
	}
	return nil
}

func isBoolean(flag Flag) bool {
	return flag.Type != nil && reflectx.UnpackType(flag.Type).Kind() == reflect.Bool
}

// Assign populates the exported fields of v from the parsed flag values, using
// the "flag" struct tag to match fields to flag names.
func Assign(values map[string][]string, v interface{}) error {
	return config.Assign(NewSource(values), v)
}

func isGiven(value string) bool {
	return value != ""
}
