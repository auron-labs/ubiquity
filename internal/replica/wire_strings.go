package replica

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"unicode/utf8"
)

const wireBytePrefix = "~unison-bytes:"

// JSON strings alone cannot round-trip POSIX filename bytes. Apply the same
// lossless encoding to nested names, paths, pattern specs and symlink targets.
func wireStrings(value reflect.Value, encode bool) (reflect.Value, error) {
	out := reflect.New(value.Type()).Elem()
	out.Set(value)
	switch value.Kind() {
	case reflect.String:
		s := value.String()
		if encode {
			if !utf8.ValidString(s) || strings.HasPrefix(s, wireBytePrefix) {
				s = wireBytePrefix + base64.StdEncoding.EncodeToString([]byte(s))
			}
		} else if strings.HasPrefix(s, wireBytePrefix) {
			b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(s, wireBytePrefix))
			if err != nil {
				return reflect.Value{}, fmt.Errorf("invalid wire byte string: %w", err)
			}
			s = string(b)
		}
		out.SetString(s)
	case reflect.Pointer:
		if value.IsNil() {
			return out, nil
		}
		child, err := wireStrings(value.Elem(), encode)
		if err != nil {
			return reflect.Value{}, err
		}
		out.Set(reflect.New(value.Type().Elem()))
		out.Elem().Set(child)
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			if !out.Field(i).CanSet() {
				continue
			}
			child, err := wireStrings(value.Field(i), encode)
			if err != nil {
				return reflect.Value{}, err
			}
			out.Field(i).Set(child)
		}
	case reflect.Slice, reflect.Array:
		if value.Kind() == reflect.Slice {
			if value.IsNil() {
				return out, nil
			}
			out.Set(reflect.MakeSlice(value.Type(), value.Len(), value.Len()))
		}
		for i := 0; i < value.Len(); i++ {
			child, err := wireStrings(value.Index(i), encode)
			if err != nil {
				return reflect.Value{}, err
			}
			out.Index(i).Set(child)
		}
	case reflect.Map:
		if value.IsNil() {
			return out, nil
		}
		out.Set(reflect.MakeMapWithSize(value.Type(), value.Len()))
		iter := value.MapRange()
		for iter.Next() {
			key, err := wireStrings(iter.Key(), encode)
			if err != nil {
				return reflect.Value{}, err
			}
			child, err := wireStrings(iter.Value(), encode)
			if err != nil {
				return reflect.Value{}, err
			}
			out.SetMapIndex(key, child)
		}
	}
	return out, nil
}

func marshalWire(value any) ([]byte, error) {
	encoded, err := wireStrings(reflect.ValueOf(value), true)
	if err != nil {
		return nil, err
	}
	return json.Marshal(encoded.Interface())
}

func unmarshalWire(data []byte, target any) error {
	if err := json.Unmarshal(data, target); err != nil {
		return err
	}
	value := reflect.ValueOf(target).Elem()
	decoded, err := wireStrings(value, false)
	if err != nil {
		return err
	}
	value.Set(decoded)
	return nil
}

type requestJSON WireRequest
type responseJSON WireResponse

func (r WireRequest) MarshalJSON() ([]byte, error) { return marshalWire(requestJSON(r)) }
func (r *WireRequest) UnmarshalJSON(data []byte) error {
	var value requestJSON
	if err := unmarshalWire(data, &value); err != nil {
		return err
	}
	*r = WireRequest(value)
	return nil
}

func (r WireResponse) MarshalJSON() ([]byte, error) { return marshalWire(responseJSON(r)) }
func (r *WireResponse) UnmarshalJSON(data []byte) error {
	var value responseJSON
	if err := unmarshalWire(data, &value); err != nil {
		return err
	}
	*r = WireResponse(value)
	return nil
}
