package config

import (
	"reflect"

	"github.com/pasataleo/go-errorsx/pkg/errorsx"
	"github.com/pasataleo/go-reflectx/pkg/reflectx"
)

func IsRepeated(t reflect.Type) bool {
	if reflectx.CanSetString(t) {
		return false
	}
	unpacked := reflectx.UnpackType(t)
	return unpacked.Kind() == reflect.Slice && reflectx.CanSetString(unpacked.Elem())
}

func CanSetStrings(t reflect.Type) bool {
	return reflectx.CanSetString(t) || IsRepeated(t)
}

func SetStrings(value reflect.Value, values []string, fns ...reflectx.SetStringOptFn) error {
	if IsRepeated(value.Type()) {
		return setList(reflectx.Unpack(value), values, fns)
	}
	unpacked := reflectx.Unpack(value)
	var errs error
	for _, v := range values {
		if err := reflectx.SetString(unpacked, v, fns...); err != nil {
			errs = errorsx.Append(errs, err)
		}
	}
	return errs
}

func setList(list reflect.Value, values []string, fns []reflectx.SetStringOptFn) error {
	elements := reflect.MakeSlice(list.Type(), len(values), len(values))
	var errs error
	for i, v := range values {
		if err := reflectx.SetString(elements.Index(i), v, fns...); err != nil {
			errs = errorsx.Append(errs, err)
		}
	}
	list.Set(elements)
	return errs
}

func IsMissing(value reflect.Value) bool {
	if value.IsZero() {
		return true
	}
	if !IsRepeated(value.Type()) {
		return false
	}
	for value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return true
		}
		value = value.Elem()
	}
	return value.Len() == 0
}
