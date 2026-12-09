package config

import (
	"reflect"
	"strings"
	"testing"

	"github.com/pasataleo/go-errorsx/pkg/errorsx"
	"github.com/pasataleo/go-testingx/pkg/testingx"
)

type csv []string

func (c *csv) SetString(s string) error {
	*c = strings.Split(s, ",")
	return nil
}

func TestIsRepeated(t *testing.T) {
	tcs := map[string]struct {
		in   reflect.Type
		want bool
	}{
		"string":           {in: reflect.TypeFor[string](), want: false},
		"strings":          {in: reflect.TypeFor[[]string](), want: true},
		"ints":             {in: reflect.TypeFor[[]int](), want: true},
		"pointer_elements": {in: reflect.TypeFor[[]*int](), want: true},
		"pointer_to_list":  {in: reflect.TypeFor[*[]string](), want: true},
		"settable_list":    {in: reflect.TypeFor[csv](), want: false},
		"list_of_maps":     {in: reflect.TypeFor[[]map[string]string](), want: false},
		"nested_lists":     {in: reflect.TypeFor[[][]string](), want: false},
	}
	for name, tc := range tcs {
		t.Run(name, func(t *testing.T) {
			testingx.Call(t, IsRepeated, tc.in).Equal(tc.want)
		})
	}
}

func TestCanSetStrings(t *testing.T) {
	tcs := map[string]struct {
		in   reflect.Type
		want bool
	}{
		"string":        {in: reflect.TypeFor[string](), want: true},
		"strings":       {in: reflect.TypeFor[[]string](), want: true},
		"settable_list": {in: reflect.TypeFor[csv](), want: true},
		"map":           {in: reflect.TypeFor[map[string]string](), want: false},
		"nested_lists":  {in: reflect.TypeFor[[][]string](), want: false},
	}
	for name, tc := range tcs {
		t.Run(name, func(t *testing.T) {
			testingx.Call(t, CanSetStrings, tc.in).Equal(tc.want)
		})
	}
}

func TestSetStrings(t *testing.T) {
	t.Run("list takes every value", func(t *testing.T) {
		var got []int
		testingx.Call(t, SetStrings, reflect.ValueOf(&got).Elem(), []string{"80", "443"}).NoError()
		testingx.Capture(t, got).Equal([]int{80, 443})
	})

	t.Run("list replaces what it held", func(t *testing.T) {
		got := []string{"default"}
		testingx.Call(t, SetStrings, reflect.ValueOf(&got).Elem(), []string{"a", "b"}).NoError()
		testingx.Capture(t, got).Equal([]string{"a", "b"})
	})

	t.Run("pointer to list is allocated", func(t *testing.T) {
		var got *[]string
		testingx.Call(t, SetStrings, reflect.ValueOf(&got).Elem(), []string{"a"}).NoError()
		testingx.Capture(t, got).Equal(&[]string{"a"})
	})

	t.Run("settable list is one value", func(t *testing.T) {
		var got csv
		testingx.Call(t, SetStrings, reflect.ValueOf(&got).Elem(), []string{"a,b"}).NoError()
		testingx.Capture(t, got).Equal(csv{"a", "b"})
	})

	t.Run("single value keeps the last", func(t *testing.T) {
		var got string
		testingx.Call(t, SetStrings, reflect.ValueOf(&got).Elem(), []string{"a", "b"}).NoError()
		testingx.Capture(t, got).Equal("b")
	})

	t.Run("each bad element is an error", func(t *testing.T) {
		var got []int
		testingx.Call(t, SetStrings, reflect.ValueOf(&got).Elem(), []string{"x", "1", "y"}).ErrorContains(`failed to parse "x"; int required`)
		err := SetStrings(reflect.ValueOf(&got).Elem(), []string{"x", "1", "y"})
		testingx.Capture(t, len(errorsx.Errors(err))).Equal(2)
	})
}

func TestIsMissing(t *testing.T) {
	tcs := map[string]struct {
		in   interface{}
		want bool
	}{
		"zero_string":     {in: new(string), want: true},
		"set_string":      {in: ptr("a"), want: false},
		"nil_list":        {in: new([]string), want: true},
		"empty_list":      {in: &[]string{}, want: true},
		"full_list":       {in: &[]string{"a"}, want: false},
		"nil_list_ptr":    {in: new(*[]string), want: true},
		"empty_list_ptr":  {in: ptr(&[]string{}), want: true},
		"empty_settable":  {in: &csv{}, want: false},
		"zero_settable":   {in: new(csv), want: true},
		"full_list_ptr":   {in: ptr(&[]string{"a"}), want: false},
		"zero_int":        {in: new(int), want: true},
		"set_pointer_int": {in: ptr(ptr(0)), want: false},
	}
	for name, tc := range tcs {
		t.Run(name, func(t *testing.T) {
			testingx.Call(t, IsMissing, reflect.ValueOf(tc.in).Elem()).Equal(tc.want)
		})
	}
}

func ptr[T any](v T) *T {
	return &v
}
