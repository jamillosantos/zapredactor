package redactreflection

import (
	"reflect"
	"slices"
	"strings"
	"time"

	"go.uber.org/zap/zapcore"

	"github.com/jamillosantos/zapredactor"
	"github.com/jamillosantos/zapredactor/redactors"
)

type redactInfo struct {
	allow    bool
	hidden   bool
	redactor redactors.Redactor
}

type redactByReflection struct {
	val                 interface{}
	info                map[string]redactInfo
	fieldNameExtractor  func(s reflect.StructField) string
	includeUndocumented bool
}

// MarshalLogObject implements zapcore.ObjectMarshaler, so zap needs no proxy to log the value.
func (r redactByReflection) MarshalLogObject(encoder zapcore.ObjectEncoder) error {
	val := reflect.ValueOf(r.val)
	// The capacity covers the usual nesting, so that following pointers allocates only here.
	seen := make([]any, 0, 8)
	if val.Kind() == reflect.Pointer {
		seen = append(seen, r.val)
		val = val.Elem()
	}
	if val, seen, ok := unwrap(val, seen); ok {
		r.walk(encoder, val, "", seen)
	}
	return nil
}

// addField adds a field to the encoder considering the type of the value.
func addField(encoder zapcore.ObjectEncoder, field string, value interface{}) {
	switch v := value.(type) {
	case string:
		encoder.AddString(field, v)
	case bool:
		encoder.AddBool(field, v)
	case int:
		encoder.AddInt(field, v)
	case int8:
		encoder.AddInt8(field, v)
	case int16:
		encoder.AddInt16(field, v)
	case int32:
		encoder.AddInt32(field, v)
	case int64:
		encoder.AddInt64(field, v)
	case uint:
		encoder.AddUint(field, v)
	case uint8:
		encoder.AddUint8(field, v)
	case uint16:
		encoder.AddUint16(field, v)
	case uint32:
		encoder.AddUint32(field, v)
	case uint64:
		encoder.AddUint64(field, v)
	case uintptr:
		encoder.AddUintptr(field, v)
	case float32:
		encoder.AddFloat32(field, v)
	case float64:
		encoder.AddFloat64(field, v)
	case complex64:
		encoder.AddComplex64(field, v)
	case complex128:
		encoder.AddComplex128(field, v)
	case []byte:
		encoder.AddBinary(field, v)
	case time.Time:
		encoder.AddTime(field, v)
	case *time.Time:
		if v == nil {
			_ = encoder.AddReflected(field, nil)
			return
		}
		encoder.AddTime(field, *v)
	case time.Duration:
		encoder.AddDuration(field, v)
	case *time.Duration:
		if v == nil {
			_ = encoder.AddReflected(field, nil)
			return
		}
		encoder.AddDuration(field, *v)
	case error:
		encoder.AddString(field, v.Error())
	case zapcore.ObjectMarshaler:
		_ = encoder.AddObject(field, v)
	case zapcore.ArrayMarshaler:
		_ = encoder.AddArray(field, v)
	default:
		_ = encoder.AddReflected(field, v)
	}
}

// unwrap follows the pointers and interfaces of v down to the struct or map to walk. seen holds the pointers and maps
// on the way from the root, and comes back with the ones v adds. When there is nothing to walk it returns false and v
// itself, to be logged as a single value, or the zero Value when v is already in seen: a cycle.
func unwrap(v reflect.Value, seen []any) (reflect.Value, []any, bool) {
	val := v
	for val.Kind() == reflect.Pointer || val.Kind() == reflect.Interface {
		// An error is logged as its message: most of them have no exported fields to walk.
		if val.IsNil() || val.Type().Implements(errorType) {
			return v, seen, false
		}
		if val.Kind() == reflect.Pointer {
			if slices.Contains(seen, val.Interface()) {
				return reflect.Value{}, seen, false
			}
			seen = append(seen, val.Interface())
		}
		val = val.Elem()
	}
	switch {
	case val.Kind() == reflect.Struct && val.Type() != timeType:
		return val, seen, true
	case val.Kind() == reflect.Map:
		var ref any = val.UnsafePointer()
		if slices.Contains(seen, ref) {
			return reflect.Value{}, seen, false
		}
		return val, append(seen, ref), true
	}
	return v, seen, false
}

// walk logs the fields of the struct, or the entries of the map, in val.
func (r redactByReflection) walk(encoder zapcore.ObjectEncoder, val reflect.Value, prefix string, seen []any) {
	if val.Kind() == reflect.Map {
		for _, key := range val.MapKeys() {
			r.add(encoder, prefix, key.String(), val.MapIndex(key), false, seen)
		}
		return
	}
	typ := val.Type()
	for i := range val.NumField() {
		field := typ.Field(i)
		tag, tagged := field.Tag.Lookup("redact")
		if name, _, _ := strings.Cut(tag, ","); field.PkgPath != "" || name == "-" {
			continue
		}
		r.add(encoder, prefix, r.fieldNameExtractor(field), val.Field(i), tagged, seen)
	}
}

// add logs one struct field or map entry: walked when it leads to a struct or a map, as a single value otherwise.
func (r redactByReflection) add(encoder zapcore.ObjectEncoder, prefix, name string, v reflect.Value, tagged bool, seen []any) {
	path := name
	if prefix != "" {
		path = prefix + "." + name
	}
	info, listed := r.info[path]
	if info.hidden {
		return
	}
	// The results get their own names: assigning to seen would move it to the heap for the closure below.
	val, valSeen, ok := unwrap(v, seen)
	if ok {
		_ = encoder.AddObject(name, zapcore.ObjectMarshalerFunc(func(encoder zapcore.ObjectEncoder) error {
			r.walk(encoder, val, path, valSeen)
			return nil
		}))
		return
	}
	// A cycle is left out: walking it again would never end.
	if !val.IsValid() || (!listed && !tagged && !r.includeUndocumented) {
		return
	}
	if info.allow {
		addField(encoder, name, val.Interface())
		return
	}
	zapredactor.AddRedacted(encoder, name, val.Interface(), info.redactor)
}

// timeType is logged as a value instead of being walked: all its fields are unexported.
var timeType = reflect.TypeOf(time.Time{})

var errorType = reflect.TypeFor[error]()
