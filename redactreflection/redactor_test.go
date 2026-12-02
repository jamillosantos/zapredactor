package redactreflection

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/jamillosantos/zapredactor/redactors"
)

type testWalkFieldsStructSub struct {
	SubField1 string
	SubField2 int
	SubField3 string `json:"sub_field_3"`
}

type testWalkFieldsStructSub2 struct {
	SubField1 string `json:"subField1"`
}

type testWalkFieldsStruct struct {
	Name        string
	Sub         testWalkFieldsStructSub
	Sub2        testWalkFieldsStructSub2 `json:"sub_2"`
	Map         map[string]any           `redact:"this_map"`
	hiddenField string
}

var defaultTestingValue = testWalkFieldsStruct{
	Name: "name_value",
	Sub: testWalkFieldsStructSub{
		SubField1: "sub_field1_value",
		SubField2: 2222,
		SubField3: "sub_field_3_value",
	},
	Sub2: testWalkFieldsStructSub2{
		SubField1: "sub2_field1_value",
	},
	Map: map[string]any{
		"map_key1": "map_value1",
		"map_key2": "map_value2",
	},

	hiddenField: "hidden_value",
}

func Test_redactByReflection_Redact(t *testing.T) {
	t.Run("should redact all fields when the undocumented ones are included", func(t *testing.T) {
		var logData bytes.Buffer
		c := zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&logData), zapcore.DebugLevel)
		logger := zap.New(c)

		data := defaultTestingValue

		logger.Info("message", Redact("data", data, WithUndocumentedFields(true)))
		_ = logger.Sync()
		logString := logData.String()
		assert.NotContains(t, logString, `name_value`)
		assert.NotContains(t, logString, `sub_field1_value`)
		assert.NotContains(t, logString, `2222`)
		assert.NotContains(t, logString, `sub_field_3_value`)
		assert.NotContains(t, logString, `sub2_field1_value`)
		assert.NotContains(t, logString, `map_value1`)
		assert.NotContains(t, logString, `map_value2`)
		assert.Contains(t, logString, `"Name":"[redacted]"`)
		assert.Contains(t, logString, `"SubField1":"[redacted]"`)
		assert.Contains(t, logString, `"SubField2":"[redacted]"`)
		assert.Contains(t, logString, `"sub_field_3":"[redacted]"`)
		assert.Contains(t, logString, `"subField1":"[redacted]"`)
		assert.Contains(t, logString, `"map_key1":"[redacted]"`)
		assert.Contains(t, logString, `"map_key2":"[redacted]"`)
	})

	t.Run("when the input is a map", func(t *testing.T) {
		t.Run("should redact all fields", func(t *testing.T) {
			var logData bytes.Buffer
			c := zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&logData), zapcore.DebugLevel)
			logger := zap.New(c)

			logger.Info("message", Redact("data", map[string]any{
				"name": "name_value",
				"sub": map[string]any{
					"sub_field1":  "sub_field1_value",
					"sub_field2":  2222,
					"sub_field_3": "sub_field_3_value",
				},
				"sub2": testWalkFieldsStructSub2{
					SubField1: "sub2_field1_value",
				},
			}, WithUndocumentedFields(true)))
			_ = logger.Sync()
			logString := logData.String()
			assert.NotContains(t, logString, `name_value`)
			assert.NotContains(t, logString, `sub_field1_value`)
			assert.NotContains(t, logString, `2222`)
			assert.NotContains(t, logString, `sub_field_3_value`)
			assert.NotContains(t, logString, `sub2_field1_value`)
			assert.Contains(t, logString, `"name":"[redacted]"`)
			assert.Contains(t, logString, `"sub_field1":"[redacted]"`)
			assert.Contains(t, logString, `"sub_field2":"[redacted]"`)
			assert.Contains(t, logString, `"sub_field_3":"[redacted]"`)
			assert.Contains(t, logString, `"subField1":"[redacted]"`)
		})
	})

	t.Run("should redact all fields that are not allowed", func(t *testing.T) {
		var logData bytes.Buffer
		c := zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&logData), zapcore.DebugLevel)
		logger := zap.New(c)

		data := defaultTestingValue

		logger.Info("message", Redact("data", data,
			WithAllowFields("Name", "Sub.SubField2", "sub_2.subField1", "this_map.map_key1"),
			WithUndocumentedFields(true),
		))
		_ = logger.Sync()
		logString := logData.String()
		assert.NotContains(t, logString, `sub_field1_value`)
		assert.NotContains(t, logString, `sub_field_3_value`)
		assert.Contains(t, logString, `"Name":"name_value"`)
		assert.Contains(t, logString, `"SubField1":"[redacted]"`)
		assert.Contains(t, logString, `"SubField2":2222`)
		assert.Contains(t, logString, `"sub_field_3":"[redacted]"`)
		assert.Contains(t, logString, `"subField1":"sub2_field1_value"`)
		assert.Contains(t, logString, `"map_key1":"map_value1"`)
	})

	t.Run("should redact fields with a custom redactor", func(t *testing.T) {
		var logData bytes.Buffer
		c := zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&logData), zapcore.DebugLevel)
		logger := zap.New(c)

		data := defaultTestingValue
		data.Sub.SubField1 = "1234567890124321" // fake PAN number

		logger.Info("message", Redact("data", data,
			WithRedactor("Sub.SubField1", redactors.PAN64),
		))

		_ = logger.Sync()
		logString := logData.String()

		assert.Contains(t, logString, `"SubField1":"123456******4321"`)
	})

	t.Run("should hide a field", func(t *testing.T) {
		var logData bytes.Buffer
		c := zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&logData), zapcore.DebugLevel)
		logger := zap.New(c)

		data := defaultTestingValue

		logger.Info("message", Redact("data", data,
			WithHiddenField("Sub.SubField1", "sub_2.subField1"),
			WithUndocumentedFields(true),
		))

		_ = logger.Sync()
		logString := logData.String()
		assert.NotContains(t, logString, `"SubField1"`)
		assert.NotContains(t, logString, `"subField1"`)
	})

	t.Run("should ignore the fields that are not listed or tagged", func(t *testing.T) {
		enc := zapcore.NewMapObjectEncoder()

		Redact("data", struct {
			Listed string
			Tagged string `redact:""`
			Other  string
		}{Listed: "listed_value", Tagged: "tagged_value", Other: "other_value"}, WithAllowFields("Listed")).AddTo(enc)

		assert.Equal(t, map[string]any{"Listed": "listed_value", "Tagged": "[redacted]"}, enc.Fields["data"])
	})

	t.Run("should skip a field tagged with redact:\"-\"", func(t *testing.T) {
		var logData bytes.Buffer
		c := zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&logData), zapcore.DebugLevel)
		logger := zap.New(c)

		logger.Info("message", Redact("data", struct {
			Kept    string
			Skipped string `redact:"-"`
		}{Kept: "kept_value", Skipped: "skipped_value"}, WithAllowFields("Kept", "Skipped", "-")))

		_ = logger.Sync()
		assert.Contains(t, logData.String(), `"data":{"Kept":"kept_value"}`)
	})

	t.Run("should log a time.Time struct field as a value", func(t *testing.T) {
		var logData bytes.Buffer
		c := zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&logData), zapcore.DebugLevel)
		logger := zap.New(c)

		date := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)

		logger.Info("message", Redact("data", struct {
			Allowed  time.Time
			Redacted time.Time
		}{Allowed: date, Redacted: date}, WithAllowFields("Allowed"), WithUndocumentedFields(true)))

		_ = logger.Sync()
		assert.Contains(t, logData.String(), `"data":{"Allowed":1609459200,"Redacted":"[redacted]"}`)
	})

	t.Run("should log allowed nil time pointers as null", func(t *testing.T) {
		var logData bytes.Buffer
		c := zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&logData), zapcore.DebugLevel)
		logger := zap.New(c)

		logger.Info("message", Redact("data", struct {
			Time     *time.Time
			Duration *time.Duration
		}{}, WithAllowFields("Time", "Duration")))

		_ = logger.Sync()
		assert.Contains(t, logData.String(), `"data":{"Time":null,"Duration":null}`)
	})

	t.Run("should render all fields types", func(t *testing.T) {
		var logData bytes.Buffer
		c := zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&logData), zapcore.DebugLevel)
		logger := zap.New(c)

		date := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)

		logger.Info("message", Redact("data",
			map[string]any{
				"string":     "string_value",
				"bool":       true,
				"int":        123,
				"int8":       int8(123),
				"int16":      int16(123),
				"int32":      int32(123),
				"int64":      int64(123),
				"uint":       uint(123),
				"uint8":      uint8(123),
				"uint16":     uint16(123),
				"uint32":     uint32(123),
				"uint64":     uint64(123),
				"uintptr":    uintptr(123),
				"float32":    float32(123.123),
				"float64":    123.123,
				"complex64":  complex64(123.123),
				"complex128": complex128(123.123),
				"bytearray":  []byte("bytearray_value"),
				"time":       date,
				"*time":      &date,
				"duration":   time.Second * 10,
				"error":      errors.New("error"),
			},
			WithAllowFields(
				"string",
				"bool",
				"int",
				"int8",
				"int16",
				"int32",
				"int64",
				"uint",
				"uint8",
				"uint16",
				"uint32",
				"uint64",
				"uintptr",
				"float32",
				"float64",
				"complex64",
				"complex128",
				"bytearray",
				"time",
				"*time",
				"duration",
				"error",
			),
		))

		_ = logger.Sync()
		logString := logData.String()
		assert.Contains(t, logString, `"string":"string_value"`)
		assert.Contains(t, logString, `"bool":true`)
		assert.Contains(t, logString, `"int":123`)
		assert.Contains(t, logString, `"int8":123`)
		assert.Contains(t, logString, `"int16":123`)
		assert.Contains(t, logString, `"int32":123`)
		assert.Contains(t, logString, `"int64":123`)
		assert.Contains(t, logString, `"uint":123`)
		assert.Contains(t, logString, `"uint8":123`)
		assert.Contains(t, logString, `"uint16":123`)
		assert.Contains(t, logString, `"uint32":123`)
		assert.Contains(t, logString, `"uint64":123`)
		assert.Contains(t, logString, `"uintptr":123`)
		assert.Contains(t, logString, `"float32":123.123`)
		assert.Contains(t, logString, `"float64":123.123`)
		assert.Contains(t, logString, `"complex64":"123.123+0i"`)
		assert.Contains(t, logString, `"complex128":"123.123+0i"`)
		assert.Contains(t, logString, `"bytearray":"Ynl0ZWFycmF5X3ZhbHVl"`)
		assert.Contains(t, logString, `"time":1609459200`)
		assert.Contains(t, logString, `"*time":1609459200`)
		assert.Contains(t, logString, `"duration":10`)
		assert.Contains(t, logString, `"error":"error"`)
	})
}

// redactedJSON returns what the JSON encoder writes for the value alone, under the "data" key.
func redactedJSON(t *testing.T, val any, opts ...ReflectionOption) string {
	t.Helper()
	buf, err := zapcore.NewJSONEncoder(zapcore.EncoderConfig{}).EncodeEntry(zapcore.Entry{}, []zap.Field{Redact("data", val, opts...)})
	require.NoError(t, err)
	return buf.String()
}

func Test_redactByReflection_pointersAndInterfaces(t *testing.T) {
	type address struct{ Street, City string }
	type node struct {
		Name string
		Next *node
	}

	addr := &address{Street: "street_value", City: "city_value"}
	const walkedAddr = `{"Street":"[redacted]","City":"city_value"}`
	str := "string_value"
	date := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)

	first, second := &node{Name: "first"}, &node{Name: "second"}
	first.Next, second.Next = second, first
	selfMap := map[string]any{"name": "name_value"}
	selfMap["self"] = selfMap

	allow := func(paths ...string) ReflectionOption { return WithAllowFields(paths...) }

	// Every case also logs the undocumented fields.
	tests := []struct {
		name string
		data any
		opt  ReflectionOption
		want string
	}{
		{"pointer to a struct", struct{ F *address }{addr}, allow("F.City"), `{"F":` + walkedAddr + `}`},
		{"pointer to a pointer", struct{ F **address }{&addr}, allow("F.City"), `{"F":` + walkedAddr + `}`},
		{"pointer to a map", struct{ F *map[string]string }{&map[string]string{"City": "city_value"}}, allow("F.City"), `{"F":{"City":"city_value"}}`},
		{"allowed pointer to a struct", struct{ F *address }{addr}, allow("F"), `{"F":{"Street":"[redacted]","City":"[redacted]"}}`},
		{"nil pointer", struct{ F *address }{}, allow(), `{"F":"[redacted]"}`},
		{"allowed nil pointer", struct{ F *address }{}, allow("F"), `{"F":null}`},
		{"interface holding a struct", struct{ F any }{*addr}, allow("F.City"), `{"F":` + walkedAddr + `}`},
		{"interface holding a pointer", struct{ F any }{addr}, allow("F.City"), `{"F":` + walkedAddr + `}`},
		{"interface holding a scalar", struct{ Allowed, Redacted any }{"scalar_value", "scalar_value"}, allow("Allowed"), `{"Allowed":"scalar_value","Redacted":"[redacted]"}`},
		{"nil interface", struct{ Allowed, Redacted any }{}, allow("Allowed"), `{"Allowed":null,"Redacted":"[redacted]"}`},
		{"interface holding an error", struct{ F error }{errors.New("error_value")}, allow("F"), `{"F":"error_value"}`},
		{"pointer as a map value", map[string]*address{"k": addr}, allow("k.City"), `{"k":` + walkedAddr + `}`},
		{"nil pointer as a map value", map[string]*address{"k": nil}, allow("k"), `{"k":null}`},
		{"interface as a map value", map[string]any{"k": addr}, allow("k.City"), `{"k":` + walkedAddr + `}`},
		{"self-referencing struct", first, allow(), `{"Name":"[redacted]","Next":{"Name":"[redacted]"}}`},
		{"self-referencing map", selfMap, allow(), `{"name":"[redacted]"}`},
		{"pointer to a string", struct{ Allowed, Nil, Redacted *string }{&str, nil, &str}, allow("Allowed", "Nil"), `{"Allowed":"string_value","Nil":null,"Redacted":"[redacted]"}`},
		{"pointer to a time.Time", struct{ Allowed, Nil, Redacted *time.Time }{&date, nil, &date}, allow("Allowed", "Nil"), `{"Allowed":1609459200000000000,"Nil":null,"Redacted":"[redacted]"}`},
		{"hidden pointer to a struct", struct {
			Kept string
			F    *address
		}{"kept_value", addr}, WithHiddenField("F"), `{"Kept":"[redacted]"}`},
		{"hidden struct", struct {
			Kept string
			F    address
		}{"kept_value", *addr}, WithHiddenField("F"), `{"Kept":"[redacted]"}`},
		{"hidden map", map[string]any{"kept": "kept_value", "k": map[string]any{"City": "city_value"}}, WithHiddenField("k"), `{"kept":"[redacted]"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := redactedJSON(t, tt.data, tt.opt, WithUndocumentedFields(true))
			assert.JSONEq(t, `{"data":`+tt.want+`}`, got)
		})
	}
}

// The types below have the shapes protoc-gen-go generates: nested messages by pointer, and a oneof as an interface
// field holding a pointer to a wrapper with no json tag.
type testProtoAddress struct{ Street, City string }

type testProtoCard struct {
	HolderName string            `json:"holder_name,omitempty"`
	FirstSix   string            `json:"first_six,omitempty"`
	Billing    *testProtoAddress `json:"billing,omitempty"`
}

type isTestProtoSourceAttributes interface{ isTestProtoSourceAttributes() }

type testProtoSourceCard struct{ Card *testProtoCard }

func (*testProtoSourceCard) isTestProtoSourceAttributes() {}

type testProtoSource struct {
	state      int
	ID         string `json:"id,omitempty"`
	Attributes isTestProtoSourceAttributes
}

type testProtoEvent struct {
	Source *testProtoSource `json:"source,omitempty"`
}

func Test_redactByReflection_protobufShapes(t *testing.T) {
	event := testProtoEvent{Source: &testProtoSource{
		state: 1,
		ID:    "fs-1",
		Attributes: &testProtoSourceCard{Card: &testProtoCard{
			HolderName: "Joe",
			FirstSix:   "411111",
			Billing:    &testProtoAddress{Street: "Rua do Professor", City: "Natal"},
		}},
	}}

	got := redactedJSON(t, &event,
		WithAllowFields(
			"source.id",
			"source.Attributes.Card.first_six",
			"source.Attributes.Card.billing.City",
		),
		WithUndocumentedFields(true),
	)

	assert.Equal(t, `{"data":{"source":{"id":"fs-1","Attributes":{"Card":{"holder_name":"[redacted]","first_six":"411111","billing":{"Street":"[redacted]","City":"Natal"}}}}}}`+"\n", got)
}
