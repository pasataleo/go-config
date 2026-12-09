package args

import (
	"reflect"
	"strings"
	"testing"

	"github.com/pasataleo/go-config/pkg/config"
	"github.com/pasataleo/go-config/pkg/defaults"
	"github.com/pasataleo/go-config/pkg/flags"
	"github.com/pasataleo/go-config/pkg/inject"
	"github.com/pasataleo/go-config/pkg/required"
	reflectx "github.com/pasataleo/go-reflectx/pkg/reflectx/testing"
	"github.com/pasataleo/go-testingx/pkg/diff"
	"github.com/pasataleo/go-testingx/pkg/render"
	"github.com/pasataleo/go-testingx/pkg/testingx"
)

type build struct {
	Project string `arg:"0" default:"." usage:"project directory"`
}

type sizeDiff struct {
	Base string `arg:"0" required:"base"`
	Head string `arg:"1" required:"head"`
}

type resize struct {
	Width  uint    `arg:"0" required:"width"`
	Height uint    `arg:"1" required:"height"`
	Scale  float64 `arg:"2" default:"1.0"`
}

type tail struct {
	File  string `arg:"0" required:"file"`
	Lines *int   `arg:"1"`
}

type tags []string

func (t *tags) SetString(s string) error {
	*t = strings.Split(s, ",")
	return nil
}

type label struct {
	Issue int  `arg:"0" required:"issue"`
	Tags  tags `arg:"1" required:"tags"`
}

type env struct {
	Command string   `arg:"0" required:"command"`
	Vars    []string `arg:"1"`
}

type copyCmd struct {
	Src       string `arg:"0" required:"src"`
	Mode      string `flag:"mode" default:"0644"`
	Recursive bool   `flag:"recursive"`
	Dst       string `arg:"1" required:"dst"`
}

type Paths struct {
	Src string `arg:"0" required:"src"`
}

type embedded struct {
	Paths
	Dst string `arg:"1" required:"dst"`
}

type noArgs struct {
	Verbose bool `flag:"verbose"`
}

func newConfig(source *Source, flagValues map[string][]string) *config.Config {
	return config.New(
		source,
		flags.NewSource(flagValues),
		new(defaults.Source),
		new(required.Source),
	)
}

func TestAssign(t *testing.T) {
	tcs := map[string]struct {
		values    []string
		flags     map[string][]string
		in        interface{}
		want      interface{}
		unclaimed []string
	}{
		"optional_given": {
			values: []string{"app"},
			in:     new(build),
			want:   &build{Project: "app"},
		},
		"optional_defaulted": {
			in:   new(build),
			want: &build{Project: "."},
		},
		"required_pair": {
			values: []string{"a", "b"},
			in:     new(sizeDiff),
			want:   &sizeDiff{Base: "a", Head: "b"},
		},
		"converted": {
			values: []string{"800", "600"},
			in:     new(resize),
			want:   &resize{Width: 800, Height: 600, Scale: 1.0},
		},
		"converted_with_optional": {
			values: []string{"800", "600", "2.5"},
			in:     new(resize),
			want:   &resize{Width: 800, Height: 600, Scale: 2.5},
		},
		"pointer_left_nil": {
			values: []string{"log"},
			in:     new(tail),
			want:   &tail{File: "log"},
		},
		"pointer_set": {
			values: []string{"log", "10"},
			in:     new(tail),
			want:   &tail{File: "log", Lines: ptr(10)},
		},
		"settable_list_is_one_argument": {
			values: []string{"7", "bug,ui"},
			in:     new(label),
			want:   &label{Issue: 7, Tags: tags{"bug", "ui"}},
		},
		"repeated_takes_the_rest": {
			values: []string{"run", "A=1", "B=2"},
			in:     new(env),
			want:   &env{Command: "run", Vars: []string{"A=1", "B=2"}},
		},
		"repeated_takes_none": {
			values: []string{"run"},
			in:     new(env),
			want:   &env{Command: "run"},
		},
		"flags_between_arguments": {
			values: []string{"a", "b"},
			flags:  map[string][]string{"recursive": {""}},
			in:     new(copyCmd),
			want:   &copyCmd{Src: "a", Dst: "b", Mode: "0644", Recursive: true},
		},
		"embedded_in_walk_order": {
			values: []string{"a", "b"},
			in:     new(embedded),
			want:   &embedded{Paths: Paths{Src: "a"}, Dst: "b"},
		},
		"no_arg_fields_claim_nothing": {
			values:    []string{"anything", "else"},
			in:        new(noArgs),
			want:      new(noArgs),
			unclaimed: []string{"anything", "else"},
		},
		"separator_ends_flags": {
			values: []string{"a", "--", "b"},
			in:     new(sizeDiff),
			want:   &sizeDiff{Base: "a", Head: "b"},
		},
		"only_the_first_separator": {
			values: []string{"run", "--", "--", "x"},
			in:     new(env),
			want:   &env{Command: "run", Vars: []string{"--", "x"}},
		},
		"separator_not_unclaimed": {
			values:    []string{"a", "--", "b"},
			in:        new(noArgs),
			want:      new(noArgs),
			unclaimed: []string{"a", "b"},
		},
		"extra_left_unclaimed": {
			values:    []string{"a", "b", "c", "d"},
			in:        new(sizeDiff),
			want:      &sizeDiff{Base: "a", Head: "b"},
			unclaimed: []string{"c", "d"},
		},
	}
	for name, tc := range tcs {
		t.Run(name, func(t *testing.T) {
			source := NewSource(tc.values)
			testingx.Call(t, newConfig(source, tc.flags).Assign, tc.in).NoError()
			testingx.Capture(t, tc.in).Equal(tc.want)
			testingx.Capture(t, source.Validate(Find(tc.in))).Equal(tc.unclaimed)
		})
	}
}

func TestAssign_errors(t *testing.T) {
	tcs := map[string]struct {
		values []string
		in     interface{}
		want   string
	}{
		"missing_required": {
			values: []string{"a"},
			in:     new(sizeDiff),
			want:   "required value not set: head",
		},
		"bad_conversion": {
			values: []string{"800", "abc"},
			in:     new(resize),
			want:   `unable to read height: failed to parse "abc"; uint required`,
		},
		"repeated_needs_one_when_required": {
			values: nil,
			in: new(struct {
				Files []string `arg:"0" required:"files"`
			}),
			want: "required value not set: files",
		},
	}
	for name, tc := range tcs {
		t.Run(name, func(t *testing.T) {
			testingx.Call(t, newConfig(NewSource(tc.values), nil).Assign, tc.in).ErrorContains(tc.want)
		})
	}
}

func TestAssignFunc(t *testing.T) {
	in := new(sizeDiff)
	testingx.Call(t, Assign, []string{"a", "b"}, in).NoError()
	testingx.Capture(t, in).Equal(&sizeDiff{Base: "a", Head: "b"})
}

func TestAssignFunc_tooMany(t *testing.T) {
	testingx.Call(t, Assign, []string{"a", "b", "c", "d"}, new(sizeDiff)).ErrorContains("too many arguments: c d")
}

func TestAssignFunc_tooManyWithoutArgFields(t *testing.T) {
	testingx.Call(t, Assign, []string{"anything"}, new(noArgs)).ErrorContains("too many arguments: anything")
}

func TestValidate(t *testing.T) {
	tcs := map[string]struct {
		values []string
		in     interface{}
		want   []string
	}{
		"no_arguments_declared":   {values: []string{"a", "--", "b"}, in: new(noArgs), want: []string{"a", "b"}},
		"nothing_given":           {in: new(noArgs)},
		"fewer_than_declared":     {values: []string{"a"}, in: new(sizeDiff)},
		"as_many_as_declared":     {values: []string{"a", "b"}, in: new(sizeDiff)},
		"more_than_declared":      {values: []string{"a", "b", "c"}, in: new(sizeDiff), want: []string{"c"}},
		"repeated_takes_the_rest": {values: []string{"run", "a", "b"}, in: new(env)},
	}
	for name, tc := range tcs {
		t.Run(name, func(t *testing.T) {
			testingx.Call(t, NewSource(tc.values).Validate, Find(tc.in)).Equal(tc.want)
		})
	}
}

func TestAssign_repeatable(t *testing.T) {
	source := NewSource([]string{"a", "b"})
	cfg := newConfig(source, nil)
	first, second := new(sizeDiff), new(struct {
		Head string `arg:"1"`
	})

	testingx.Call(t, cfg.Assign, second).NoError()
	testingx.Call(t, cfg.Assign, first).NoError()
	testingx.Call(t, cfg.Assign, second).NoError()
	testingx.Capture(t, []interface{}{first.Base, first.Head, second.Head}).Equal([]interface{}{"a", "b", "b"})
}

func TestFind(t *testing.T) {
	testingx.Call(t, Find, new(copyCmd)).Equal([]Arg{
		{Path: "Src", Index: 0, Name: "src", Type: reflect.TypeFor[string](), Required: true},
		{Path: "Dst", Index: 1, Name: "dst", Type: reflect.TypeFor[string](), Required: true},
	}, diff.WithDiffer(new(reflectx.TypeDiffer)),
		diff.WithRenderOpts(render.NewOpts(t, render.WithRenderer(new(reflectx.TypeRenderer)))))

	testingx.Call(t, Find, new(env)).Equal([]Arg{
		{Path: "Command", Index: 0, Name: "command", Type: reflect.TypeFor[string](), Required: true},
		{Path: "Vars", Index: 1, Name: "vars", Type: reflect.TypeFor[[]string](), Repeated: true},
	}, diff.WithDiffer(new(reflectx.TypeDiffer)),
		diff.WithRenderOpts(render.NewOpts(t, render.WithRenderer(new(reflectx.TypeRenderer)))))
}

func TestFind_invalid(t *testing.T) {
	tcs := map[string]struct {
		in   interface{}
		want string
	}{
		"optional_before_required": {
			in: new(struct {
				A string `arg:"0"`
				B string `arg:"1" required:"b"`
			}),
			want: `required argument "b" follows optional argument "a"`,
		},
		"repeated_not_last": {
			in: new(struct {
				A []string `arg:"0"`
				B string   `arg:"1"`
			}),
			want: `repeated argument "a" must be the last argument, but "b" follows it`,
		},
		"gap": {
			in: new(struct {
				A string `arg:"0"`
				C string `arg:"2"`
			}),
			want: `argument "c" takes index 2, but no argument takes index 1`,
		},
		"same_index_different_names": {
			in: new(struct {
				A string `arg:"0"`
				B string `arg:"0"`
			}),
			want: `A and B both take argument 0, but name it "a" and "b"`,
		},
		"same_index_different_shapes": {
			in: new(struct {
				A string   `arg:"0;files"`
				B []string `arg:"0;files"`
			}),
			want: `A and B both take argument "files", but only B takes the arguments after it`,
		},
		"no_index": {
			in: new(struct {
				A string `arg:"a"`
			}),
			want: `arg tag "a" doesn't start with an index`,
		},
		"negative_index": {
			in: new(struct {
				A string `arg:"-1"`
			}),
			want: `arg tag "-1" doesn't start with an index`,
		},
		"not_settable": {
			in: new(struct {
				A map[string]string `arg:"0"`
			}),
			want: `"map[string]string" can't set from string`,
		},
	}
	for name, tc := range tcs {
		t.Run(name, func(t *testing.T) {
			testingx.PanicsAs[string](t, nil, Find, tc.in).Contains(tc.want)
		})
	}
}

func ptr[T any](v T) *T {
	return &v
}

func TestFind_names(t *testing.T) {
	in := new(struct {
		BaseRef    string `arg:"0"`
		HTTPServer string `arg:"1"`
		File2      string `arg:"2"`
		Src        string `arg:"3;source"`
	})

	names := []string{}
	for _, arg := range Find(in) {
		names = append(names, arg.Name)
	}
	testingx.Capture(t, names).Equal([]string{"base-ref", "http-server", "file2", "source"})
}

func TestFind_orderedByIndex(t *testing.T) {
	testingx.Call(t, Find, new(struct {
		Dst string `arg:"1"`
		Src string `arg:"0"`
	})).Equal([]Arg{
		{Path: "Src", Index: 0, Name: "src", Type: reflect.TypeFor[string]()},
		{Path: "Dst", Index: 1, Name: "dst", Type: reflect.TypeFor[string]()},
	}, diff.WithDiffer(new(reflectx.TypeDiffer)),
		diff.WithRenderOpts(render.NewOpts(t, render.WithRenderer(new(reflectx.TypeRenderer)))))
}

func TestFind_sharedIndex(t *testing.T) {
	testingx.Call(t, Find, new(struct {
		Paths
		Again string `arg:"0;src" required:"src"`
	})).Equal([]Arg{
		{Path: "Again", Index: 0, Name: "src", Type: reflect.TypeFor[string](), Required: true},
	}, diff.WithDiffer(new(reflectx.TypeDiffer)),
		diff.WithRenderOpts(render.NewOpts(t, render.WithRenderer(new(reflectx.TypeRenderer)))))
}

func TestAssign_sharedIndex(t *testing.T) {
	in := new(struct {
		Paths
		Again string `arg:"0;src"`
	})

	testingx.Call(t, newConfig(NewSource([]string{"a"}), nil).Assign, in).NoError()
	testingx.Capture(t, []string{in.Src, in.Again}).Equal([]string{"a", "a"})
}

type targetModule struct {
	Target string `arg:"0;base"`
	Extra  string `arg:"2" required:"extra"`
}

func (m *targetModule) Install(*inject.Source) error { return nil }

func TestFind_modules(t *testing.T) {
	injector := inject.New()
	injector.Register(new(targetModule))

	testingx.Call(t, Find, new(sizeDiff), injector).Equal([]Arg{
		{Path: "Base", Index: 0, Name: "base", Type: reflect.TypeFor[string](), Required: true},
		{Path: "Head", Index: 1, Name: "head", Type: reflect.TypeFor[string](), Required: true},
		{Path: "0.Extra", Index: 2, Name: "extra", Type: reflect.TypeFor[string](), Required: true},
	}, diff.WithDiffer(new(reflectx.TypeDiffer)),
		diff.WithRenderOpts(render.NewOpts(t, render.WithRenderer(new(reflectx.TypeRenderer)))))
}

func TestFind_moduleLeavesAGap(t *testing.T) {
	injector := inject.New()
	injector.Register(new(targetModule))

	testingx.PanicsAs[string](t, nil, Find, new(struct{}), injector).Contains(`argument "extra" takes index 2, but no argument takes index 1`)
}

func TestAssign_modules(t *testing.T) {
	mod := new(targetModule)
	injector := inject.New()
	injector.Register(mod)
	source := NewSource([]string{"a", "b", "c", "d"})
	in := new(sizeDiff)

	testingx.Call(t, config.New(source, injector, new(required.Source)).Assign, in).NoError()
	testingx.Capture(t, []string{in.Base, in.Head, mod.Target, mod.Extra}).Equal([]string{"a", "b", "a", "c"})
	testingx.Capture(t, source.Validate(Find(in, injector))).Equal([]string{"d"})
}

type misnamedModule struct {
	Target string `arg:"0"`
}

func (m *misnamedModule) Install(*inject.Source) error { return nil }

func TestFind_moduleNamesASharedIndexDifferently(t *testing.T) {
	injector := inject.New()
	injector.Register(new(misnamedModule))

	testingx.PanicsAs[string](t, nil, Find, new(sizeDiff), injector).Contains(`Base and 0.Target both take argument 0, but name it "base" and "target"`)
}

func TestConfigFind_sameIndexDifferentShapes(t *testing.T) {
	testingx.PanicsAs[string](t, nil, config.New(NewSource(nil)).Find, new(struct {
		A string   `arg:"0;files"`
		B []string `arg:"0;files"`
	})).Equal(`A and B both take argument "files", but only B takes the arguments after it`)
}

func TestConfigFind_moduleNamesASharedIndexDifferently(t *testing.T) {
	injector := inject.New()
	injector.Register(new(misnamedModule))

	testingx.PanicsAs[string](t, nil, config.New(NewSource(nil), injector).Find, new(sizeDiff)).Equal(`Base and 0.Target both take argument 0, but name it "base" and "target"`)
}
