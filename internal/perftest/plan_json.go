package perftest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
)

var planType = reflect.TypeOf(Plan{})

// DecodePlanJSON decodes the versioned plan contract without
// encoding/json's case-insensitive struct-field matching. Every object also
// rejects duplicate keys so callers cannot observe parser-dependent
// last-value-wins behavior. $schema is accepted as string metadata at the
// plan root and is not retained in Plan.
func DecodePlanJSON(data []byte) (Plan, error) {
	if err := validateExactPlanJSON(data); err != nil {
		return Plan{}, err
	}

	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(data, &envelope); err != nil {
		return Plan{}, err
	}
	if rawSchema, exists := envelope["$schema"]; exists {
		var schema string
		if err := json.Unmarshal(rawSchema, &schema); err != nil {
			return Plan{}, errors.New("$schema must be a string")
		}
		delete(envelope, "$schema")
	}

	strictPlan, err := json.Marshal(envelope)
	if err != nil {
		return Plan{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(strictPlan))
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	var plan Plan
	if err := decoder.Decode(&plan); err != nil {
		return Plan{}, err
	}
	return plan, nil
}

func validateExactPlanJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := validateExactJSONValue(decoder, planType, true); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return errors.New("multiple JSON values are not allowed")
		}
		return err
	}
	return nil
}

func validateExactJSONValue(
	decoder *json.Decoder,
	expected reflect.Type,
	planRoot bool,
) error {
	for expected != nil && expected.Kind() == reflect.Pointer {
		expected = expected.Elem()
	}
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, composite := token.(json.Delim)
	if !composite {
		return nil
	}

	switch delimiter {
	case '{':
		return validateExactJSONObject(decoder, expected, planRoot)
	case '[':
		var element reflect.Type
		if expected != nil &&
			(expected.Kind() == reflect.Slice || expected.Kind() == reflect.Array) {
			element = expected.Elem()
		}
		for decoder.More() {
			if err := validateExactJSONValue(decoder, element, false); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil {
			return err
		}
		if closing != json.Delim(']') {
			return errors.New("json: malformed array")
		}
		return nil
	default:
		return fmt.Errorf("json: unexpected delimiter %q", delimiter)
	}
}

func validateExactJSONObject(
	decoder *json.Decoder,
	expected reflect.Type,
	planRoot bool,
) error {
	fields := exactJSONFields(expected)
	seen := make(map[string]struct{})
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		name, ok := token.(string)
		if !ok {
			return errors.New("json: object key must be a string")
		}
		if _, duplicate := seen[name]; duplicate {
			return fmt.Errorf("json: duplicate field %q", name)
		}
		seen[name] = struct{}{}

		fieldType, known := fields[name]
		if expected != nil && expected.Kind() == reflect.Map {
			fieldType = expected.Elem()
			known = true
		}
		if planRoot && name == "$schema" {
			fieldType = reflect.TypeOf("")
			known = true
		}
		if expected != nil && expected.Kind() == reflect.Struct && !known {
			return fmt.Errorf("json: unknown field %q", name)
		}
		if err := validateExactJSONValue(decoder, fieldType, false); err != nil {
			return err
		}
	}
	closing, err := decoder.Token()
	if err != nil {
		return err
	}
	if closing != json.Delim('}') {
		return errors.New("json: malformed object")
	}
	return nil
}

func exactJSONFields(expected reflect.Type) map[string]reflect.Type {
	if expected == nil {
		return nil
	}
	for expected.Kind() == reflect.Pointer {
		expected = expected.Elem()
	}
	if expected.Kind() != reflect.Struct {
		return nil
	}

	fields := make(map[string]reflect.Type, expected.NumField())
	for index := 0; index < expected.NumField(); index++ {
		field := expected.Field(index)
		tag := field.Tag.Get("json")
		name, _, _ := strings.Cut(tag, ",")
		if name == "-" {
			continue
		}
		if name == "" {
			name = field.Name
		}
		fields[name] = field.Type
	}
	return fields
}
