package flags

import (
	"reflect"
	"testing"

	"github.com/pasataleo/go-testingx/pkg/testingx"
)

func TestParse(t *testing.T) {
	tcs := map[string]struct {
		args     []string
		known    map[string]Flag
		wantVals map[string][]string
		wantArgs []string
	}{
		"empty": {
			args:     nil,
			wantVals: map[string][]string{},
			wantArgs: nil,
		},
		"positional_only": {
			args:     []string{"arg1", "arg2"},
			wantVals: map[string][]string{},
			wantArgs: []string{"arg1", "arg2"},
		},
		"long_flag_with_value": {
			args: []string{"--flag", "value"},
			wantVals: map[string][]string{
				"flag": {"value"},
			},
			wantArgs: nil,
		},
		"long_flag_with_equals": {
			args: []string{"--flag=value"},
			wantVals: map[string][]string{
				"flag": {"value"},
			},
			wantArgs: nil,
		},
		"short_flag_with_value": {
			args: []string{"-f", "value"},
			wantVals: map[string][]string{
				"f": {"value"},
			},
			wantArgs: nil,
		},
		"double_dash_separator": {
			args: []string{"command", "--flag", "value", "--", "--not-a-flag"},
			wantVals: map[string][]string{
				"flag": {"value"},
			},
			wantArgs: []string{"command", "--", "--not-a-flag"},
		},
		"boolean_flag": {
			args: []string{"--verbose"},
			wantVals: map[string][]string{
				"verbose": {""},
			},
			wantArgs: nil,
		},
		"repeated_flag": {
			args: []string{"--item", "a", "--item", "b"},
			wantVals: map[string][]string{
				"item": {"a", "b"},
			},
			wantArgs: nil,
		},
		"bool_flag_leaves_next_argument_positional": {
			args:     []string{"--verbose", "pos"},
			known:    map[string]Flag{"Verbose": {Name: "verbose", Type: reflect.TypeFor[bool]()}},
			wantVals: map[string][]string{"verbose": {""}},
			wantArgs: []string{"pos"},
		},
		"negated_bool_flag_leaves_next_argument_positional": {
			args:     []string{"--no-verbose", "pos"},
			known:    map[string]Flag{"Verbose": {Name: "verbose", Type: reflect.TypeFor[bool]()}},
			wantVals: map[string][]string{"no-verbose": {""}},
			wantArgs: []string{"pos"},
		},
		"bool_flag_with_equals": {
			args:     []string{"--verbose=false", "pos"},
			known:    map[string]Flag{"Verbose": {Name: "verbose", Type: reflect.TypeFor[bool]()}},
			wantVals: map[string][]string{"verbose": {"false"}},
			wantArgs: []string{"pos"},
		},
		"pointer_bool_flag_leaves_next_argument_positional": {
			args:     []string{"-v", "pos"},
			known:    map[string]Flag{"Verbose": {Name: "v", Type: reflect.TypeFor[*bool]()}},
			wantVals: map[string][]string{"v": {""}},
			wantArgs: []string{"pos"},
		},
		"known_non_bool_flag_takes_next_argument": {
			args:     []string{"--port", "8080", "pos"},
			known:    map[string]Flag{"Port": {Name: "port", Type: reflect.TypeFor[int]()}},
			wantVals: map[string][]string{"port": {"8080"}},
			wantArgs: []string{"pos"},
		},
		"mixed": {
			args: []string{"pos1", "--flag", "value", "pos2"},
			wantVals: map[string][]string{
				"flag": {"value"},
			},
			wantArgs: []string{"pos1", "pos2"},
		},
	}
	for name, tc := range tcs {
		t.Run(name, func(t *testing.T) {
			testingx.Call(t, Parse, tc.args, tc.known).
				Equal(tc.wantVals).
				Equal(tc.wantArgs)
		})
	}
}
