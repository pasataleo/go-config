package flags

import (
	"reflect"
	"strings"

	"github.com/pasataleo/go-reflectx/pkg/reflectx"
)

func Parse(args []string, known map[string]Flag) ([]string, map[string][]string) {
	booleans := booleanNames(known)
	values := make(map[string][]string)
	var remainingArgs []string

	for i := 0; i < len(args); i++ {
		arg := args[i]

		if arg == "--" {
			remainingArgs = append(remainingArgs, args[i:]...)
			break
		}

		if !isFlagName(arg) {
			remainingArgs = append(remainingArgs, arg)
			continue
		}

		flagName, flagValue, hasValue := strings.Cut(trimDashes(arg), "=")
		if !hasValue && !booleans[flagName] && i+1 < len(args) && !isFlagName(args[i+1]) {
			flagValue = args[i+1]
			i++
		}
		values[flagName] = append(values[flagName], flagValue)
	}

	return remainingArgs, values
}

func booleanNames(known map[string]Flag) map[string]bool {
	names := make(map[string]bool, 2*len(known))
	for _, flag := range known {
		if flag.Type != nil && reflectx.UnpackType(flag.Type).Kind() == reflect.Bool {
			names[flag.Name] = true
			names["no-"+flag.Name] = true
		}
	}
	return names
}

func trimDashes(arg string) string {
	if name, ok := strings.CutPrefix(arg, "--"); ok {
		return name
	}
	return arg[1:]
}

func isFlagName(name string) bool {
	if strings.HasPrefix(name, "--") {
		return len(name) > 2
	}

	if strings.HasPrefix(name, "-") {
		return len(name) > 1
	}

	return false
}
