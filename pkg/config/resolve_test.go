package config

import (
	"reflect"
	"testing"

	"github.com/pasataleo/go-errorsx/pkg/errorsx"
	"github.com/pasataleo/go-reflectx/pkg/reflectx"
	"github.com/pasataleo/go-testingx/pkg/testingx"
)

type resolveLog struct {
	entries []string
}

type leaf struct {
	Value string
	log   *resolveLog
	fail  bool
}

func (l *leaf) Resolve() error {
	if l.log != nil {
		l.log.entries = append(l.log.entries, "leaf "+l.Value)
	}
	if l.fail {
		return errorsx.New(InvalidValue, nil, "leaf failed")
	}
	return nil
}

type Shared struct {
	Debug *bool
	log   *resolveLog
}

func (s *Shared) Resolve() error {
	s.log.entries = append(s.log.entries, "shared")
	if s.Debug == nil {
		s.Debug = ptr(false)
	}
	return nil
}

type outer struct {
	Shared
	Inner leaf
	Ptr   *leaf
	log   *resolveLog
}

func (o *outer) Resolve() error {
	o.log.entries = append(o.log.entries, "outer")
	return nil
}

type setter struct {
	values map[string]string
	fail   string
}

func (s *setter) Name() string {
	return "setter"
}

func (s *setter) Find(_ *Config, _ reflectx.Path, _ reflect.Value, _ reflect.StructField) (interface{}, error) {
	return nil, nil
}

func (s *setter) Assign(_ *Config, path reflectx.Path, value reflect.Value, _ reflect.StructField) (bool, error) {
	if path.String() == s.fail {
		return true, errorsx.New(InvalidValue, nil, "field failed")
	}
	v, ok := s.values[path.String()]
	if !ok {
		return false, nil
	}
	value.SetString(v)
	return true, nil
}

func TestResolve_innermostFirst(t *testing.T) {
	log := new(resolveLog)
	in := &outer{
		Shared: Shared{log: log},
		Inner:  leaf{log: log},
		Ptr:    &leaf{log: log},
		log:    log,
	}
	src := &setter{values: map[string]string{"Inner.Value": "inner", "Ptr.Value": "ptr"}}

	testingx.Call(t, New(src).Assign, in).NoError()
	testingx.Capture(t, log.entries).Equal([]string{"shared", "leaf inner", "leaf ptr", "outer"})
	testingx.Capture(t, in.Debug).Equal(ptr(false))
}

func TestResolve_errorsCarryThePath(t *testing.T) {
	in := &outer{
		Shared: Shared{log: new(resolveLog)},
		Inner:  leaf{fail: true},
		log:    new(resolveLog),
	}

	err := New(&setter{}).Assign(in)

	testingx.Capture(t, err).ErrorContains("leaf failed")
	testingx.Capture(t, errorsx.GetAnnotations(errorsx.Errors(err)[0])["path"]).Equal(reflectx.Path{"Inner"})
}

func TestResolve_skippedWhenAFieldFailed(t *testing.T) {
	log := new(resolveLog)
	in := &outer{
		Shared: Shared{log: log},
		Inner:  leaf{log: log},
		log:    log,
	}

	testingx.Call(t, New(&setter{fail: "Inner.Value"}).Assign, in).ErrorContains("field failed")
	testingx.Capture(t, log.entries).Equal([]string{"shared"})
}

func TestResolve_onceForANestedAssign(t *testing.T) {
	log := new(resolveLog)
	module := &leaf{log: log}
	n := &nestedResolver{module: module}

	testingx.Call(t, New(n).Assign, &struct{ Module *leaf }{}).NoError()
	testingx.Capture(t, log.entries).Equal([]string{"leaf "})
}

type nestedResolver struct {
	module *leaf
}

func (n *nestedResolver) Name() string {
	return "nested"
}

func (n *nestedResolver) Find(_ *Config, _ reflectx.Path, _ reflect.Value, _ reflect.StructField) (interface{}, error) {
	return nil, nil
}

func (n *nestedResolver) Assign(cfg *Config, path reflectx.Path, value reflect.Value, _ reflect.StructField) (bool, error) {
	if path.String() != "Module" {
		return false, nil
	}
	if err := cfg.Assign(n.module); err != nil {
		return true, err
	}
	value.Set(reflect.ValueOf(n.module))
	return true, nil
}

func TestResolve_notCalledByFind(t *testing.T) {
	log := new(resolveLog)
	in := &outer{Shared: Shared{log: log}, log: log}

	New(&setter{}).Find(in)
	Find(&setter{}, in)

	testingx.Capture(t, log.entries).Equal([]string(nil))
}

type Promoting struct {
	Shared
}

type PromotingDeeper struct {
	Promoting
}

type ValueResolver struct {
	log *resolveLog
}

func (v ValueResolver) Resolve() error {
	v.log.entries = append(v.log.entries, "value")
	return nil
}

type promotingValue struct {
	ValueResolver
}

type hidingResolver struct {
	Shared
}

type promotingHidden struct {
	hidingResolver
}

func TestResolve_oncePromotedToTheRoot(t *testing.T) {
	log := new(resolveLog)
	in := &Promoting{Shared: Shared{log: log}}

	testingx.Call(t, New(&setter{}).Assign, in).NoError()
	testingx.Capture(t, log.entries).Equal([]string{"shared"})
}

func TestResolve_oncePromotedToAField(t *testing.T) {
	log := new(resolveLog)
	in := &struct{ Field Promoting }{Field: Promoting{Shared: Shared{log: log}}}

	testingx.Call(t, New(&setter{}).Assign, in).NoError()
	testingx.Capture(t, log.entries).Equal([]string{"shared"})
}

func TestResolve_oncePromotedThroughSeveralLevels(t *testing.T) {
	log := new(resolveLog)
	in := &PromotingDeeper{Promoting: Promoting{Shared: Shared{log: log}}}

	testingx.Call(t, New(&setter{}).Assign, in).NoError()
	testingx.Capture(t, log.entries).Equal([]string{"shared"})
}

func TestResolve_oncePromotedFromAValueReceiver(t *testing.T) {
	log := new(resolveLog)
	in := &promotingValue{ValueResolver: ValueResolver{log: log}}

	testingx.Call(t, New(&setter{}).Assign, in).NoError()
	testingx.Capture(t, log.entries).Equal([]string{"value"})
}

func TestResolve_notPromotedFromAnUnexportedEmbed(t *testing.T) {
	log := new(resolveLog)
	in := &promotingHidden{hidingResolver: hidingResolver{Shared: Shared{log: log}}}

	testingx.Call(t, New(&setter{}).Assign, in).NoError()
	testingx.Capture(t, log.entries).Equal([]string(nil))
}
