package flags

import (
	"reflect"
	"strings"
	"testing"

	"github.com/pasataleo/go-config/pkg/config"
	"github.com/pasataleo/go-config/pkg/defaults"
	"github.com/pasataleo/go-config/pkg/inject"
	"github.com/pasataleo/go-config/pkg/required"
	reflectx "github.com/pasataleo/go-reflectx/pkg/reflectx/testing"
	"github.com/pasataleo/go-testingx/pkg/diff"
	"github.com/pasataleo/go-testingx/pkg/render"
	"github.com/pasataleo/go-testingx/pkg/testingx"
)

func TestFind(t *testing.T) {
	tcs := map[string]struct {
		in   interface{}
		want map[string]Flag
	}{
		"empty": {
			in:   &struct{}{},
			want: map[string]Flag{},
		},
		"private": {
			in: &struct {
				hidden string
			}{},
			want: map[string]Flag{},
		},
		"unclaimed": {
			in: &struct {
				Unclaimed string
			}{},
			want: map[string]Flag{},
		},
		"claimed": {
			in: &struct {
				Claimed string `flag:"claimed"`
			}{},
			want: map[string]Flag{
				"Claimed": {
					Name: "claimed",
					Type: reflect.TypeFor[string](),
				},
			},
		},
	}
	for name, tc := range tcs {
		t.Run(name, func(t *testing.T) {
			testingx.Call(t, Find, tc.in).Equal(tc.want,
				diff.WithDiffer(new(reflectx.TypeDiffer)),
				diff.WithRenderOpts(render.NewOpts(t, render.WithRenderer(new(reflectx.TypeRenderer)))))
		})
	}
}

func TestAssign(t *testing.T) {
	tcs := map[string]struct {
		values map[string][]string
		in     interface{}
		want   interface{}
	}{
		"empty": {
			values: map[string][]string{},
			in:     &struct{}{},
			want:   &struct{}{},
		},
		"private": {
			values: map[string][]string{},
			in: &struct {
				hidden string
			}{},
			want: &struct {
				hidden string
			}{},
		},
		"unclaimed": {
			values: map[string][]string{},
			in: &struct {
				Unclaimed string
			}{},
			want: &struct {
				Unclaimed string
			}{},
		},
		"claimed": {
			values: map[string][]string{
				"claimed": {"value"},
			},
			in: &struct {
				Claimed string `flag:"claimed"`
			}{},
			want: &struct {
				Claimed string `flag:"claimed"`
			}{
				Claimed: "value",
			},
		},
		"no_value": {
			values: map[string][]string{},
			in: &struct {
				Claimed string `flag:"claimed"`
			}{},
			want: &struct {
				Claimed string `flag:"claimed"`
			}{},
		},
		// A pointer field is only allocated when a flag sets it.
		"pointer_no_value": {
			values: map[string][]string{},
			in: &struct {
				Count *int  `flag:"count"`
				On    *bool `flag:"on"`
			}{},
			want: &struct {
				Count *int  `flag:"count"`
				On    *bool `flag:"on"`
			}{},
		},
		"pointer_zero_value": {
			values: map[string][]string{
				"count": {"0"},
			},
			in: &struct {
				Count *int `flag:"count"`
			}{},
			want: &struct {
				Count *int `flag:"count"`
			}{
				Count: ptr(0),
			},
		},
		"repeated_slices": {
			values: map[string][]string{
				"tag":  {"a", "b"},
				"port": {"80", "443"},
			},
			in: &struct {
				Tags  []string `flag:"tag"`
				Ports []int    `flag:"port"`
			}{},
			want: &struct {
				Tags  []string `flag:"tag"`
				Ports []int    `flag:"port"`
			}{
				Tags:  []string{"a", "b"},
				Ports: []int{80, 443},
			},
		},
		"slice_no_value": {
			values: map[string][]string{},
			in: &struct {
				Tags []string `flag:"tag"`
			}{},
			want: &struct {
				Tags []string `flag:"tag"`
			}{},
		},
		"settable_slice_is_one_value": {
			values: map[string][]string{
				"tags": {"a,b", "c"},
			},
			in: &struct {
				Tags tags `flag:"tags"`
			}{},
			want: &struct {
				Tags tags `flag:"tags"`
			}{
				Tags: tags{"c"},
			},
		},
		"pointer_negated": {
			values: map[string][]string{
				"no-on": {""},
			},
			in: &struct {
				On *bool `flag:"on"`
			}{},
			want: &struct {
				On *bool `flag:"on"`
			}{
				On: ptr(false),
			},
		},
	}
	for name, tc := range tcs {
		t.Run(name, func(t *testing.T) {
			testingx.Call(t, Assign, tc.values, tc.in).NoError()
			testingx.Capture(t, tc.in).Equal(
				tc.want,
				diff.WithRenderOpts(render.NewOpts(t, render.WithSkipUnexported(true))))
		})
	}
}

func ptr[T any](v T) *T {
	return &v
}

type tags []string

func (t *tags) SetString(s string) error {
	*t = strings.Split(s, ",")
	return nil
}

func TestAssign_sliceElementErrors(t *testing.T) {
	in := &struct {
		Ports []int `flag:"port"`
	}{}

	testingx.Call(t, Assign, map[string][]string{"port": {"80", "http"}}, in).ErrorContains(`unable to read --port: failed to parse "http"; int required`)
}

func TestAssign_sliceFlagReplacesDefault(t *testing.T) {
	in := &struct {
		Tags []string `flag:"tag" default:"x,y"`
	}{}

	values := map[string][]string{"tag": {"a"}}
	testingx.Call(t, config.New(NewSource(values), new(defaults.Source)).Assign, in).NoError()
	testingx.Capture(t, in.Tags).Equal([]string{"a"})
}

func TestFind_slice(t *testing.T) {
	in := &struct {
		Tags []string `flag:"tag"`
	}{}

	testingx.Call(t, Find, in).Equal(map[string]Flag{
		"Tags": {Name: "tag", Type: reflect.TypeFor[[]string]()},
	}, diff.WithDiffer(new(reflectx.TypeDiffer)),
		diff.WithRenderOpts(render.NewOpts(t, render.WithRenderer(new(reflectx.TypeRenderer)))))
}

func TestParse_sliceFlagTakesValues(t *testing.T) {
	known := Find(&struct {
		Tags []bool `flag:"tag"`
	}{})

	testingx.Call(t, Parse, []string{"--tag", "true", "--tag", "false"}, known).
		Equal(map[string][]string{"tag": {"true", "false"}}).
		Equal([]string(nil))
}

// TestAssign_leavesUnsetFieldsToLaterSources runs flags ahead of defaults and
// required, as a program does. A flag that was not given must leave its field
// as it was, or those sources see a value that nobody set.
func TestAssign_leavesUnsetFieldsToLaterSources(t *testing.T) {
	t.Run("default applies", func(t *testing.T) {
		in := &struct {
			Count *int `flag:"count" default:"5"`
		}{}

		testingx.Call(t, config.New(NewSource(nil), new(defaults.Source)).Assign, in).NoError()
		testingx.Capture(t, in.Count).Equal(ptr(5))
	})

	t.Run("flag beats default", func(t *testing.T) {
		in := &struct {
			Count *int `flag:"count" default:"5"`
		}{}

		values := map[string][]string{"count": {"0"}}
		testingx.Call(t, config.New(NewSource(values), new(defaults.Source)).Assign, in).NoError()
		testingx.Capture(t, in.Count).Equal(ptr(0))
	})

	t.Run("required reports it missing", func(t *testing.T) {
		in := &struct {
			Name *string `flag:"name" required:"name"`
		}{}

		testingx.Call(t, config.New(NewSource(nil), new(required.Source)).Assign, in).ErrorCode(config.MissingValue)
	})
}

func TestAssign_negatedFlagWithValue(t *testing.T) {
	in := &struct {
		On bool `flag:"on"`
	}{}

	testingx.Call(t, Assign, map[string][]string{"no-on": {"x"}}, in).ErrorContains("--no-on takes no value")
}

func TestValidate(t *testing.T) {
	type cfg struct {
		Debug bool   `flag:"debug"`
		Trace *bool  `flag:"trace"`
		Name  string `flag:"name"`
	}
	known := Find(new(cfg))

	tcs := map[string]struct {
		values map[string][]string
		want   map[string]string
	}{
		"known":                    {values: map[string][]string{"debug": {""}, "name": {"x"}}, want: map[string]string{}},
		"negated_bool":             {values: map[string][]string{"no-debug": {""}}, want: map[string]string{}},
		"negated_bool_pointer":     {values: map[string][]string{"no-trace": {""}}, want: map[string]string{}},
		"negated_non_bool":         {values: map[string][]string{"no-name": {""}}, want: map[string]string{"no-name": "name"}},
		"unknown_with_a_neighbour": {values: map[string][]string{"debgu": {""}}, want: map[string]string{"debgu": "debug"}},
	}
	for name, tc := range tcs {
		t.Run(name, func(t *testing.T) {
			testingx.Call(t, NewSource(tc.values).Validate, known).Equal(tc.want)
		})
	}
}

type pipeModule struct {
	Pipe bool `flag:"pipe"`
}

func (m *pipeModule) Install(*inject.Source) error { return nil }

type socketModule struct {
	Socket string `flag:"socket"`
}

func (m *socketModule) Install(*inject.Source) error { return nil }

func TestFind_modules(t *testing.T) {
	injector := inject.New()
	injector.Register(new(pipeModule), new(socketModule))
	in := &struct {
		Pipe bool `flag:"verbose"`
	}{}

	testingx.Call(t, Find, in, injector).Equal(map[string]Flag{
		"Pipe":     {Name: "verbose", Type: reflect.TypeFor[bool]()},
		"0.Pipe":   {Name: "pipe", Type: reflect.TypeFor[bool]()},
		"1.Socket": {Name: "socket", Type: reflect.TypeFor[string]()},
	}, diff.WithDiffer(new(reflectx.TypeDiffer)),
		diff.WithRenderOpts(render.NewOpts(t, render.WithRenderer(new(reflectx.TypeRenderer)))))
}

func TestFind_config(t *testing.T) {
	injector := inject.New()
	injector.Register(new(pipeModule))
	in := &struct{}{}

	testingx.Call(t, Find, in, config.New(injector)).Equal(map[string]Flag{
		"0.Pipe": {Name: "pipe", Type: reflect.TypeFor[bool]()},
	}, diff.WithDiffer(new(reflectx.TypeDiffer)),
		diff.WithRenderOpts(render.NewOpts(t, render.WithRenderer(new(reflectx.TypeRenderer)))))
}

func TestParse_moduleBooleanLeavesArgument(t *testing.T) {
	injector := inject.New()
	injector.Register(new(pipeModule))

	remaining, values := Parse([]string{"--pipe", "serve"}, Find(&struct{}{}, injector))
	testingx.Capture(t, []interface{}{remaining, values}).Equal([]interface{}{
		[]string{"serve"}, map[string][]string{"pipe": {""}},
	})
}

func TestValidate_moduleFlags(t *testing.T) {
	injector := inject.New()
	injector.Register(new(socketModule))

	source := NewSource(map[string][]string{"socket": {"/tmp/s"}})
	testingx.Call(t, source.Validate, Find(&struct{}{}, injector)).Equal(map[string]string{})
}

type debugModule struct {
	Debug string `flag:"debug"`
}

func (m *debugModule) Install(*inject.Source) error { return nil }

func TestFind_booleanDisagreement(t *testing.T) {
	testingx.PanicsAs[string](t, nil, Find, &struct {
		A bool   `flag:"debug"`
		B string `flag:"debug"`
	}{}).Equal("A and B both read --debug, but only A is a boolean")
}

func TestFind_moduleBooleanDisagreement(t *testing.T) {
	injector := inject.New()
	injector.Register(new(debugModule))

	testingx.PanicsAs[string](t, nil, Find, &struct {
		Debug bool `flag:"debug"`
	}{}, injector).Equal("0.Debug and Debug both read --debug, but only Debug is a boolean")
}

func TestFind_sharedFlagsAgree(t *testing.T) {
	injector := inject.New()
	injector.Register(new(debugModule))

	testingx.Call(t, Find, &struct {
		Debug string `flag:"debug"`
		Count int    `flag:"count"`
		Again string `flag:"count"`
	}{}, injector).Equal(map[string]Flag{
		"Debug":   {Name: "debug", Type: reflect.TypeFor[string]()},
		"Count":   {Name: "count", Type: reflect.TypeFor[int]()},
		"Again":   {Name: "count", Type: reflect.TypeFor[string]()},
		"0.Debug": {Name: "debug", Type: reflect.TypeFor[string]()},
	}, diff.WithDiffer(new(reflectx.TypeDiffer)),
		diff.WithRenderOpts(render.NewOpts(t, render.WithRenderer(new(reflectx.TypeRenderer)))))
}

func TestConfigFind_booleanDisagreement(t *testing.T) {
	testingx.PanicsAs[string](t, nil, config.New(NewSource(nil)).Find, &struct {
		A bool   `flag:"debug"`
		B string `flag:"debug"`
	}{}).Equal("A and B both read --debug, but only A is a boolean")
}
