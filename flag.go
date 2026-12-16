package cli

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"
)

type (
	// FlagDef is implemented by Flag[T] so heterogeneous typed flags can be
	// declared together in a Flags composite literal.
	FlagDef interface {
		flagSpec() flagSpec
	}

	// Flags is a slice of FlagDef for composite-literal flag declarations.
	Flags []FlagDef

	// Flag defines a typed CLI flag for any Go type T.
	// Built-in types (string, bool, int, int64, uint, uint64, float64,
	// time.Duration, []string) are parsed automatically; custom types only
	// need to provide Parse.
	Flag[T any] struct {
		Default     T
		Parse       func(string) (T, error)
		Validate    func(T) error
		Name        string
		Short       string
		Usage       string
		Env         string
		Placeholder string
		Required    bool
		Hidden      bool
	}

	flagSpec struct {
		defaultVal  any
		parse       func(raw string, prev any) (any, error)
		validate    func(any) error
		name        string
		short       string
		usage       string
		env         string
		placeholder string
		defaultStr  string
		required    bool
		hidden      bool
		isBool      bool
		isSlice     bool
	}

	// FlagSet holds flag definitions and parsed values for a command invocation.
	FlagSet struct {
		specs   map[string]flagSpec
		shorts  map[string]string
		values  map[string]any
		wasSet  map[string]bool
		order   []string
		args    []string
		stopArg bool
	}

	staticFlagDef struct {
		spec flagSpec
	}
)

// ErrHelp is returned by FlagSet.Parse when -h or --help is encountered.
var ErrHelp = errors.New("cli: help requested")

func (f Flag[T]) flagSpec() flagSpec {
	t := reflect.TypeFor[T]()
	isBool := f.Parse == nil && t.Kind() == reflect.Bool
	isSlice := f.Parse == nil && t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.String

	spec := flagSpec{
		name:        f.Name,
		short:       f.Short,
		usage:       f.Usage,
		env:         f.Env,
		required:    f.Required,
		hidden:      f.Hidden,
		placeholder: f.Placeholder,
		isBool:      isBool,
		isSlice:     isSlice,
		defaultVal:  f.Default,
		defaultStr:  formatFlagValue(f.Default),
		parse: func(raw string, prev any) (any, error) {
			if f.Parse != nil {
				return f.Parse(raw)
			}
			if isSlice {
				existing, _ := prev.([]string)
				out := append([]string(nil), existing...)
				out = append(out, raw)
				return out, nil
			}
			return parseValue[T](raw)
		},
	}

	if f.Validate != nil {
		spec.validate = func(v any) error {
			tv, ok := v.(T)
			if !ok {
				return fmt.Errorf("flag --%s: unexpected type %T", f.Name, v)
			}
			return f.Validate(tv)
		}
	}

	return spec
}

// NewFlagSet creates an initialized FlagSet with optional initial flag definitions.
func NewFlagSet(defs ...FlagDef) *FlagSet {
	fs := &FlagSet{
		specs:  make(map[string]flagSpec),
		shorts: make(map[string]string),
		values: make(map[string]any),
		wasSet: make(map[string]bool),
	}
	for _, d := range defs {
		if d != nil {
			fs.addSpec(d.flagSpec())
		}
	}
	return fs
}

func (fs *FlagSet) addSpec(spec flagSpec) {
	if spec.name == "" {
		return
	}
	if _, exists := fs.specs[spec.name]; !exists {
		fs.order = append(fs.order, spec.name)
	}
	fs.specs[spec.name] = spec
	if spec.short != "" {
		fs.shorts[spec.short] = spec.name
	}
	fs.values[spec.name] = spec.defaultVal
}

// Add registers a typed Flag[T] on the FlagSet using Go 1.27 generic methods.
func (fs *FlagSet) Add[T any](f Flag[T]) *FlagSet {
	fs.addSpec(f.flagSpec())
	return fs
}

// Value retrieves a parsed flag value with type safety using Go 1.27 generic methods.
func (fs *FlagSet) Value[T any](name string) (T, bool) {
	var zero T
	if fs == nil {
		return zero, false
	}
	v, ok := fs.values[name]
	if !ok {
		return zero, false
	}
	tv, ok := v.(T)
	if !ok {
		return zero, false
	}
	return tv, true
}

// IsSet reports whether the named flag was explicitly provided via CLI arguments or env.
func (fs *FlagSet) IsSet(name string) bool {
	if fs == nil {
		return false
	}
	return fs.wasSet[name]
}

// Args returns the positional arguments remaining after flag parsing.
func (fs *FlagSet) Args() []string {
	if fs == nil {
		return nil
	}
	return fs.args
}

// Parse parses arguments into the FlagSet.
func (fs *FlagSet) Parse(args []string) error {
	fs.args = nil
	for i := 0; i < len(args); i++ {
		arg := args[i]

		if arg == "--" {
			fs.args = append(fs.args, args[i+1:]...)
			break
		}

		if (arg == "-h" || arg == "--help") && !fs.hasExplicitHelp() {
			return ErrHelp
		}

		if strings.HasPrefix(arg, "--") && len(arg) > 2 {
			if err := fs.parseLongFlag(arg[2:], args, &i); err != nil {
				return err
			}
			continue
		}

		if strings.HasPrefix(arg, "-") && len(arg) > 1 {
			if err := fs.parseShortOrSingleDashFlag(arg[1:], args, &i); err != nil {
				return err
			}
			continue
		}

		fs.args = append(fs.args, arg)
		if fs.stopArg {
			fs.args = append(fs.args, args[i+1:]...)
			break
		}
	}

	return fs.finalizeFlags()
}

func (fs *FlagSet) hasExplicitHelp() bool {
	_, ok := fs.specs["help"]
	return ok || fs.shorts["h"] != ""
}

func (fs *FlagSet) parseLongFlag(body string, args []string, idx *int) error {
	name, rawVal, hasVal := strings.Cut(body, "=")

	if _, exists := fs.specs[name]; !exists && strings.HasPrefix(name, "no-") {
		baseName := strings.TrimPrefix(name, "no-")
		if spec, ok := fs.specs[baseName]; ok && spec.isBool && !hasVal {
			fs.values[baseName] = false
			fs.wasSet[baseName] = true
			return nil
		}
	}

	spec, ok := fs.specs[name]
	if !ok {
		return fmt.Errorf("unknown flag: --%s", name)
	}
	return fs.parseSingle(spec, rawVal, hasVal, args, idx)
}

func (fs *FlagSet) parseShortOrSingleDashFlag(body string, args []string, idx *int) error {
	name, rawVal, hasVal := strings.Cut(body, "=")

	if spec, ok := fs.specs[name]; ok {
		return fs.parseSingle(spec, rawVal, hasVal, args, idx)
	}

	if len(name) == 1 {
		longName, ok := fs.shorts[name]
		if !ok {
			return fmt.Errorf("unknown flag: -%s", name)
		}
		return fs.parseSingle(fs.specs[longName], rawVal, hasVal, args, idx)
	}

	for j := range len(name) {
		ch := string(name[j])
		longName, ok := fs.shorts[ch]
		if !ok {
			return fmt.Errorf("unknown flag: -%s", ch)
		}
		spec := fs.specs[longName]
		isLast := j == len(name)-1
		if spec.isBool {
			if isLast && hasVal {
				return fs.parseSingle(spec, rawVal, true, args, idx)
			}
			fs.values[spec.name] = true
			fs.wasSet[spec.name] = true
			continue
		}
		if !isLast {
			return fs.parseSingle(spec, name[j+1:], true, args, idx)
		}
		return fs.parseSingle(spec, rawVal, hasVal, args, idx)
	}
	return nil
}

func (fs *FlagSet) finalizeFlags() error {
	for _, name := range fs.order {
		spec := fs.specs[name]
		if !fs.wasSet[name] && spec.env != "" {
			if err := fs.applyEnv(name, spec); err != nil {
				return err
			}
		}

		if spec.required && !fs.wasSet[name] {
			return fmt.Errorf("required flag --%s not set", name)
		}

		if spec.validate != nil && (fs.wasSet[name] || spec.required) {
			if err := spec.validate(fs.values[name]); err != nil {
				return fmt.Errorf("flag --%s: %w", name, err)
			}
		}
	}
	return nil
}

func (fs *FlagSet) applyEnv(name string, spec flagSpec) error {
	envVal, ok := os.LookupEnv(spec.env)
	if !ok {
		return nil
	}
	if spec.isSlice {
		var prev any
		for part := range strings.SplitSeq(envVal, ",") {
			v, err := spec.parse(strings.TrimSpace(part), prev)
			if err != nil {
				return fmt.Errorf("flag --%s (env %s): %w", name, spec.env, err)
			}
			prev = v
		}
		fs.values[name] = prev
	} else {
		v, err := spec.parse(envVal, fs.values[name])
		if err != nil {
			return fmt.Errorf("flag --%s (env %s): %w", name, spec.env, err)
		}
		fs.values[name] = v
	}
	fs.wasSet[name] = true
	return nil
}

func (fs *FlagSet) parseSingle(spec flagSpec, rawVal string, hasVal bool, args []string, idx *int) error {
	if spec.isBool {
		if !hasVal {
			fs.values[spec.name] = true
			fs.wasSet[spec.name] = true
			return nil
		}
		v, err := spec.parse(rawVal, fs.values[spec.name])
		if err != nil {
			return fmt.Errorf("invalid value %q for flag --%s: %w", rawVal, spec.name, err)
		}
		fs.values[spec.name] = v
		fs.wasSet[spec.name] = true
		return nil
	}

	if !hasVal {
		if *idx+1 >= len(args) {
			return fmt.Errorf("flag --%s requires a value", spec.name)
		}
		*idx++
		rawVal = args[*idx]
	}

	var prev any
	if fs.wasSet[spec.name] {
		prev = fs.values[spec.name]
	}
	v, err := spec.parse(rawVal, prev)
	if err != nil {
		return fmt.Errorf("invalid value %q for flag --%s: %w", rawVal, spec.name, err)
	}
	fs.values[spec.name] = v
	fs.wasSet[spec.name] = true
	return nil
}

// UsageString formats all non-hidden flags for display in command help output.
func (fs *FlagSet) UsageString() string {
	if fs == nil || len(fs.order) == 0 {
		return ""
	}

	type row struct {
		left  string
		right string
	}
	var rows []row
	maxLeft := 0

	for _, name := range fs.order {
		spec := fs.specs[name]
		if spec.hidden {
			continue
		}

		var lb strings.Builder
		if spec.short != "" {
			lb.WriteString("-" + spec.short + ", ")
		} else {
			lb.WriteString("    ")
		}
		lb.WriteString("--" + spec.name)
		if !spec.isBool {
			ph := spec.placeholder
			if ph == "" {
				ph = "<value>"
			}
			lb.WriteString(" " + ph)
		}

		var rb strings.Builder
		rb.WriteString(spec.usage)
		var meta []string
		if spec.defaultStr != "" && spec.defaultStr != "false" && spec.defaultStr != "0" && spec.defaultStr != "0s" {
			meta = append(meta, "default: "+spec.defaultStr)
		}
		if spec.env != "" {
			meta = append(meta, "env: "+spec.env)
		}
		if spec.required {
			meta = append(meta, "required")
		}
		if len(meta) > 0 {
			if rb.Len() > 0 {
				rb.WriteString(" ")
			}
			rb.WriteString("(" + strings.Join(meta, ", ") + ")")
		}

		left := lb.String()
		if len(left) > maxLeft {
			maxLeft = len(left)
		}
		rows = append(rows, row{left: left, right: rb.String()})
	}

	if len(rows) == 0 {
		return ""
	}

	var b strings.Builder
	for i, r := range rows {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("  " + r.left)
		if r.right != "" {
			b.WriteString(strings.Repeat(" ", maxLeft-len(r.left)+2) + r.right)
		}
	}
	return b.String()
}

// parseValue parses a string into any built-in Go flag type T.
func parseValue[T any](raw string) (T, error) {
	var zero T
	v, err := parseByType(reflect.TypeFor[T](), raw)
	if err != nil {
		return zero, err
	}
	return v.(T), nil
}

func parseByType(t reflect.Type, raw string) (any, error) {
	if t == reflect.TypeFor[time.Duration]() {
		return time.ParseDuration(raw)
	}

	rv := reflect.New(t).Elem()
	switch t.Kind() {
	case reflect.String:
		rv.SetString(raw)
	case reflect.Bool:
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, err
		}
		rv.SetBool(v)
	case reflect.Int, reflect.Int64:
		v, err := strconv.ParseInt(raw, 0, 64)
		if err != nil {
			return nil, err
		}
		rv.SetInt(v)
	case reflect.Uint, reflect.Uint64:
		v, err := strconv.ParseUint(raw, 0, 64)
		if err != nil {
			return nil, err
		}
		rv.SetUint(v)
	case reflect.Float64:
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, err
		}
		rv.SetFloat(v)
	case reflect.Slice:
		if t.Elem().Kind() != reflect.String {
			return nil, fmt.Errorf("unsupported slice type %s (provide Flag.Parse)", t)
		}
		rv.Set(reflect.ValueOf([]string{raw}))
	default:
		return nil, fmt.Errorf("unsupported flag type %s (provide Flag.Parse)", t)
	}
	return rv.Interface(), nil
}

func formatFlagValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case time.Duration:
		return x.String()
	case []string:
		return strings.Join(x, ",")
	case fmt.Stringer:
		return x.String()
	default:
		return fmt.Sprint(x)
	}
}

// flagsFromStruct derives FlagDefs from struct tags on type F.
func flagsFromStruct[F any]() (Flags, error) {
	t := reflect.TypeFor[F]()
	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("cli: flag struct type %s must be a struct", t)
	}

	var defs Flags
	for i := range t.NumField() {
		field := t.Field(i)
		if !field.IsExported() {
			continue
		}
		name := field.Tag.Get("flag")
		if name == "-" {
			continue
		}
		if name == "" {
			name = strings.ToLower(field.Name)
		}

		ft := field.Type
		isSlice := ft.Kind() == reflect.Slice && ft.Elem().Kind() == reflect.String
		defStr := field.Tag.Get("default")
		defVal := reflect.Zero(ft).Interface()
		if defStr != "" {
			if isSlice {
				var items []string
				for part := range strings.SplitSeq(defStr, ",") {
					items = append(items, strings.TrimSpace(part))
				}
				defVal = items
			} else {
				var err error
				defVal, err = parseByType(ft, defStr)
				if err != nil {
					return nil, fmt.Errorf("field %s default: %w", field.Name, err)
				}
			}
		} else if _, err := parseByType(ft, "0"); err != nil && ft.Kind() != reflect.String && !isSlice && ft != reflect.TypeFor[time.Duration]() {
			return nil, fmt.Errorf("field %s: unsupported flag field type %s", field.Name, ft)
		}

		defs = append(defs, Flag[any]{
			Name:        name,
			Short:       field.Tag.Get("short"),
			Usage:       field.Tag.Get("usage"),
			Env:         field.Tag.Get("env"),
			Placeholder: field.Tag.Get("placeholder"),
			Required:    field.Tag.Get("required") == "true",
			Hidden:      field.Tag.Get("hidden") == "true",
			Default:     defVal,
		}.withType(ft, isSlice))
	}
	return defs, nil
}

// withType binds a Flag[any] to a concrete reflect.Type for struct-tag flag derivation.
func (f Flag[T]) withType(ft reflect.Type, isSlice bool) FlagDef {
	spec := flagSpec{
		name:        f.Name,
		short:       f.Short,
		usage:       f.Usage,
		env:         f.Env,
		required:    f.Required,
		hidden:      f.Hidden,
		placeholder: f.Placeholder,
		isBool:      ft.Kind() == reflect.Bool,
		isSlice:     isSlice,
		defaultVal:  f.Default,
		defaultStr:  formatFlagValue(f.Default),
		parse: func(raw string, prev any) (any, error) {
			if isSlice {
				existing, _ := prev.([]string)
				out := append([]string(nil), existing...)
				out = append(out, raw)
				return out, nil
			}
			return parseByType(ft, raw)
		},
	}
	return staticFlagDef{spec: spec}
}

func (s staticFlagDef) flagSpec() flagSpec {
	return s.spec
}

// bindStruct populates a struct of type F from parsed values in FlagSet.
func bindStruct[F any](fs *FlagSet) (F, error) {
	var out F
	rv := reflect.ValueOf(&out).Elem()
	rt := rv.Type()
	if rt.Kind() != reflect.Struct {
		return out, fmt.Errorf("cli: flag target %s must be a struct", rt)
	}

	for i := range rt.NumField() {
		field := rt.Field(i)
		if !field.IsExported() {
			continue
		}
		name := field.Tag.Get("flag")
		if name == "-" {
			continue
		}
		if name == "" {
			name = strings.ToLower(field.Name)
		}
		val, ok := fs.values[name]
		if !ok || val == nil {
			continue
		}
		fv := rv.Field(i)
		vv := reflect.ValueOf(val)
		if vv.Type().AssignableTo(fv.Type()) {
			fv.Set(vv)
		} else if vv.Type().ConvertibleTo(fv.Type()) {
			fv.Set(vv.Convert(fv.Type()))
		}
	}
	return out, nil
}
