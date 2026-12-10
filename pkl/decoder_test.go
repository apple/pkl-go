//===----------------------------------------------------------------------===//
// Copyright © 2026 Apple Inc. and the Pkl project authors. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//===----------------------------------------------------------------------===//

package pkl

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/vmihailenco/msgpack/v5"
)

func TestDecoder_Decode(t *testing.T) {
	t.Parallel()
	type dummyStruct struct {
		Name string
	}
	type namedString string
	type namedInt int
	type namedFieldStruct struct {
		Name namedString
	}
	type urlStruct struct {
		StringValue string `pkl:"stringValue"`
	}
	type unexportedFieldStruct struct {
		Name string `pkl:"name"`
		port int
	}
	type embeddedBase struct {
		Name string `pkl:"name"`
	}
	type embeddedUnexportedStruct struct {
		embeddedBase
		Port int `pkl:"port"`
	}
	type embeddedUnexportedPointer struct {
		*embeddedBase
		Port int `pkl:"port"`
	}
	// an object with `name = "web"` and `port = 8080`
	encodeNameAndPort := func(t *testing.T, enc *msgpack.Encoder) {
		assert.NoError(t, enc.EncodeArrayLen(4))
		assert.NoError(t, enc.EncodeInt(codeObject))
		assert.NoError(t, enc.EncodeString("Server"))
		assert.NoError(t, enc.EncodeString("my.module.Server"))
		assert.NoError(t, enc.EncodeArrayLen(2)) // 2 members
		assert.NoError(t, enc.EncodeArrayLen(3)) // for members: code + name + value
		assert.NoError(t, enc.EncodeInt(codeObjectMemberProperty))
		assert.NoError(t, enc.EncodeString("name"))
		assert.NoError(t, enc.EncodeString("web"))
		assert.NoError(t, enc.EncodeArrayLen(3))
		assert.NoError(t, enc.EncodeInt(codeObjectMemberProperty))
		assert.NoError(t, enc.EncodeString("port"))
		assert.NoError(t, enc.EncodeInt(8080))
	}
	tests := map[string]struct {
		typ         reflect.Type
		data        func(t *testing.T, enc *msgpack.Encoder)
		schemas     map[string]reflect.Type
		want        any
		expectedErr error
	}{
		"should successfully decode a primitive string type": {
			typ: reflect.TypeFor[string](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeString(""))
			},
			want:        "",
			expectedErr: nil,
		},
		"should successfully decode a primitive bool type": {
			typ: reflect.TypeFor[bool](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeBool(true))
			},
			want:        true,
			expectedErr: nil,
		},
		"should successfully decode a primitive go duration type": {
			typ: reflect.TypeFor[time.Duration](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codeDuration))
				assert.NoError(t, enc.EncodeFloat64(10.0))
				assert.NoError(t, enc.EncodeString("ns"))
			},
			want:        10 * time.Nanosecond,
			expectedErr: nil,
		},
		"should successfully decode a fractional go duration type": {
			typ: reflect.TypeFor[time.Duration](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codeDuration))
				assert.NoError(t, enc.EncodeFloat64(1.5))
				assert.NoError(t, enc.EncodeString("min"))
			},
			want:        90 * time.Second,
			expectedErr: nil,
		},
		"should round a fractional go duration type to the nearest nanosecond": {
			typ: reflect.TypeFor[time.Duration](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codeDuration))
				assert.NoError(t, enc.EncodeFloat64(1.005))
				assert.NoError(t, enc.EncodeString("s"))
			},
			want:        1005 * time.Millisecond,
			expectedErr: nil,
		},
		"should successfully decode a primitive int type": {
			typ: reflect.TypeFor[int](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeInt(0))
			},
			want:        0,
			expectedErr: nil,
		},
		"should successfully decode a primitive int8 type": {
			typ: reflect.TypeFor[int8](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeInt8(int8(0)))
			},
			want:        int8(0),
			expectedErr: nil,
		},
		"should successfully decode a primitive int16 type": {
			typ: reflect.TypeFor[int16](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeInt16(int16(0)))
			},
			want:        int16(0),
			expectedErr: nil,
		},
		"should successfully decode a primitive int32 type": {
			typ: reflect.TypeFor[int32](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeInt32(int32(0)))
			},
			want:        int32(0),
			expectedErr: nil,
		},
		"should successfully decode a primitive int64 type": {
			typ: reflect.TypeFor[int64](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeInt64(int64(0)))
			},
			want:        int64(0),
			expectedErr: nil,
		},
		"should successfully decode a primitive uint type": {
			typ: reflect.TypeFor[uint](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeUint(uint64(0)))
			},
			want:        uint(0),
			expectedErr: nil,
		},
		"should successfully decode a primitive uint8 type": {
			typ: reflect.TypeFor[uint8](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeUint8(uint8(0)))
			},
			want:        uint8(0),
			expectedErr: nil,
		},
		"should successfully decode a primitive uint16 type": {
			typ: reflect.TypeFor[uint16](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeUint16(uint16(0)))
			},
			want:        uint16(0),
			expectedErr: nil,
		},
		"should successfully decode a primitive uint32 type": {
			typ: reflect.TypeFor[uint32](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeUint32(uint32(0)))
			},
			want:        uint32(0),
			expectedErr: nil,
		},
		"should successfully decode a primitive uint64 type": {
			typ: reflect.TypeFor[uint64](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeUint64(uint64(0)))
			},
			want:        uint64(0),
			expectedErr: nil,
		},
		"should successfully decode a primitive float64 type": {
			typ: reflect.TypeFor[float64](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeFloat64(float64(0)))
			},
			want:        float64(0),
			expectedErr: nil,
		},
		"should successfully decode slices with one element": {
			typ: reflect.TypeFor[[]string](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeList))
				assert.NoError(t, enc.EncodeArrayLen(1))
				assert.NoError(t, enc.EncodeString("1"))
			},
			want:        []string{"1"},
			expectedErr: nil,
		},
		"should successfully decode maps": {
			typ: reflect.TypeFor[map[string]bool](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeMap))
				assert.NoError(t, enc.EncodeMapLen(1))
				assert.NoError(t, enc.EncodeString("a"))
				assert.NoError(t, enc.EncodeBool(true))
			},
			want:        map[string]bool{"a": true},
			expectedErr: nil,
		},
		"should successfully decode struct": {
			typ: reflect.TypeFor[dummyStruct](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(4))
				assert.NoError(t, enc.EncodeInt(codeObject))
				assert.NoError(t, enc.EncodeString("dummyStruct"))
				assert.NoError(t, enc.EncodeString("my.module.dummyStruct"))
				assert.NoError(t, enc.EncodeArrayLen(1)) // 1 member
				assert.NoError(t, enc.EncodeArrayLen(3)) // for members: code + name + value
				assert.NoError(t, enc.EncodeInt(codeObjectMemberProperty))
				assert.NoError(t, enc.EncodeString("Name"))
				assert.NoError(t, enc.EncodeString("Alice"))
			},
			schemas: map[string]reflect.Type{
				"dummyStruct": reflect.TypeFor[dummyStruct](),
			},
			want:        dummyStruct{Name: "Alice"},
			expectedErr: nil,
		},
		"should convert decoded value when struct field has a convertible named type": {
			typ: reflect.TypeOf(namedFieldStruct{}),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(4))
				assert.NoError(t, enc.EncodeInt(codeObject))
				assert.NoError(t, enc.EncodeString("namedFieldStruct"))
				assert.NoError(t, enc.EncodeString("my.module.namedFieldStruct"))
				assert.NoError(t, enc.EncodeArrayLen(1)) // 1 member
				assert.NoError(t, enc.EncodeArrayLen(3)) // for members: code + name + value
				assert.NoError(t, enc.EncodeInt(codeObjectMemberProperty))
				assert.NoError(t, enc.EncodeString("Name"))
				assert.NoError(t, enc.EncodeString("Alice"))
			},
			schemas: map[string]reflect.Type{
				"namedFieldStruct": reflect.TypeOf(namedFieldStruct{}),
			},
			want:        namedFieldStruct{Name: "Alice"},
			expectedErr: nil,
		},
		"should convert decoded elements when slice has a named element type": {
			typ: reflect.TypeFor[[]namedString](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeList))
				assert.NoError(t, enc.EncodeArrayLen(1))
				assert.NoError(t, enc.EncodeString("Alice"))
			},
			want:        []namedString{"Alice"},
			expectedErr: nil,
		},
		"should convert decoded keys and values when map has named types": {
			typ: reflect.TypeFor[map[namedString]namedInt](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeMap))
				assert.NoError(t, enc.EncodeMapLen(1))
				assert.NoError(t, enc.EncodeString("a"))
				assert.NoError(t, enc.EncodeInt(1))
			},
			want:        map[namedString]namedInt{"a": 1},
			expectedErr: nil,
		},
		"should convert decoded elements when set has a named element type": {
			typ: reflect.TypeFor[map[namedString]struct{}](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeSet))
				assert.NoError(t, enc.EncodeArrayLen(1))
				assert.NoError(t, enc.EncodeString("a"))
			},
			want:        map[namedString]struct{}{"a": {}},
			expectedErr: nil,
		},
		"should convert decoded values when Pair has named types": {
			typ: reflect.TypeFor[Pair[namedString, namedInt]](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codePair))
				assert.NoError(t, enc.EncodeString("key"))
				assert.NoError(t, enc.EncodeInt(42))
			},
			want:        Pair[namedString, namedInt]{First: "key", Second: 42},
			expectedErr: nil,
		},
		"should successfully decode an interface from string value": {
			typ: reflect.TypeFor[any](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeString("hello"))
			},
			want:        "hello",
			expectedErr: nil,
		},
		"should successfully decode a duration type": {
			typ: reflect.TypeFor[Duration](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codeDuration))
				assert.NoError(t, enc.EncodeFloat64(10.0))
				assert.NoError(t, enc.EncodeString("s"))
			},
			want:        Duration{Value: 10.0, Unit: Second},
			expectedErr: nil,
		},
		"should successfully decode a nil as nil pointer": {
			typ: reflect.TypeFor[*string](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeNil())
			},
			want:        (*string)(nil),
			expectedErr: nil,
		},
		"should successfully decode a pointer type with non-empty value not nil": {
			typ: reflect.TypeFor[string](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeString("hello"))
			},
			want:        "hello",
			expectedErr: nil,
		},
		"should successfully decode float64 from int64 encoding": {
			typ: reflect.TypeFor[float64](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeInt64(int64(42)))
			},
			want:        float64(42),
			expectedErr: nil,
		},
		"should successfully decode a DataSize": {
			typ: reflect.TypeFor[DataSize](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codeDataSize))
				assert.NoError(t, enc.EncodeFloat64(512.0))
				assert.NoError(t, enc.EncodeString("mb"))
			},
			want:        DataSize{Value: 512.0, Unit: Megabytes},
			expectedErr: nil,
		},
		"should successfully decode a Pair": {
			typ: reflect.TypeFor[Pair[string, int]](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codePair))
				assert.NoError(t, enc.EncodeString("key"))
				assert.NoError(t, enc.EncodeInt(42))
			},
			want:        Pair[string, int]{First: "key", Second: 42},
			expectedErr: nil,
		},
		"should successfully decode a Pair with interface type": {
			typ: reflect.TypeFor[any](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codePair))
				assert.NoError(t, enc.EncodeString("first"))
				assert.NoError(t, enc.EncodeString("second"))
			},
			want:        Pair[any, any]{First: "first", Second: "second"},
			expectedErr: nil,
		},
		"should successfully decode an IntSeq": {
			typ: reflect.TypeFor[IntSeq](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(4))
				assert.NoError(t, enc.EncodeInt(codeIntSeq))
				assert.NoError(t, enc.EncodeInt(1))
				assert.NoError(t, enc.EncodeInt(10))
				assert.NoError(t, enc.EncodeInt(2))
			},
			want:        IntSeq{Start: 1, End: 10, Step: 2},
			expectedErr: nil,
		},
		"should successfully decode a Regex": {
			typ: reflect.TypeFor[Regex](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeRegex))
				assert.NoError(t, enc.EncodeString("[a-z]+"))
			},
			want:        Regex{Pattern: "[a-z]+"},
			expectedErr: nil,
		},
		"should successfully decode a Class": {
			typ: reflect.TypeFor[Class](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codeClass))
				assert.NoError(t, enc.EncodeString("MyClass"))
				assert.NoError(t, enc.EncodeString("my.module"))
			},
			want:        Class{Name: "MyClass", ModuleUri: "my.module"},
			expectedErr: nil,
		},
		"should successfully decode a TypeAlias": {
			typ: reflect.TypeFor[TypeAlias](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codeTypeAlias))
				assert.NoError(t, enc.EncodeString("MyAlias"))
				assert.NoError(t, enc.EncodeString("my.module"))
			},
			want:        TypeAlias{Name: "MyAlias", ModuleUri: "my.module"},
			expectedErr: nil,
		},
		"should successfully decode a Set": {
			typ: reflect.TypeFor[map[string]struct{}](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeSet))
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeString("a"))
				assert.NoError(t, enc.EncodeString("b"))
			},
			want:        map[string]struct{}{"a": {}, "b": {}},
			expectedErr: nil,
		},
		"should successfully decode bytes slice": {
			typ: reflect.TypeFor[[]byte](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeBytes))
				assert.NoError(t, enc.EncodeBytes([]byte{0x01, 0x02, 0x03}))
			},
			want:        []byte{0x01, 0x02, 0x03},
			expectedErr: nil,
		},
		"should successfully decode a Listing via slice": {
			typ: reflect.TypeFor[[]int](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeListing))
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(10))
				assert.NoError(t, enc.EncodeInt(20))
			},
			want:        []int{10, 20},
			expectedErr: nil,
		},
		"should successfully decode a Mapping via map": {
			typ: reflect.TypeFor[map[string]int](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeMapping))
				assert.NoError(t, enc.EncodeMapLen(1))
				assert.NoError(t, enc.EncodeString("x"))
				assert.NoError(t, enc.EncodeInt(99))
			},
			want:        map[string]int{"x": 99},
			expectedErr: nil,
		},
		"should successfully decode Dynamic object": {
			typ: reflect.TypeFor[Object](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(4))
				assert.NoError(t, enc.EncodeInt(codeObject))
				assert.NoError(t, enc.EncodeString("Dynamic"))
				assert.NoError(t, enc.EncodeString("pkl:base"))
				// members array with 1 property, 1 entry, 1 element
				assert.NoError(t, enc.EncodeArrayLen(3))
				// property member
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codeObjectMemberProperty))
				assert.NoError(t, enc.EncodeString("name"))
				assert.NoError(t, enc.EncodeString("Alice"))
				// entry member
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codeObjectMemberEntry))
				assert.NoError(t, enc.EncodeString("key1"))
				assert.NoError(t, enc.EncodeString("val1"))
				// element member
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codeObjectMemberElement))
				assert.NoError(t, enc.EncodeInt(0))
				assert.NoError(t, enc.EncodeString("elem0"))
			},
			want: Object{
				ModuleUri:  "pkl:base",
				Name:       "Dynamic",
				Properties: map[string]any{"name": "Alice"},
				Entries:    map[any]any{"key1": "val1"},
				Elements:   []any{"elem0"},
			},
			expectedErr: nil,
		},
		"should successfully decode interface with nil value": {
			typ: reflect.TypeFor[any](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeNil())
			},
			want:        nil,
			expectedErr: nil,
		},
		"should successfully decode interface with bool value": {
			typ: reflect.TypeFor[any](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeBool(true))
			},
			want:        true,
			expectedErr: nil,
		},
		"should successfully decode interface with int value": {
			typ: reflect.TypeFor[any](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeInt(42))
			},
			want:        42,
			expectedErr: nil,
		},
		"should successfully decode interface with Pkl Bytes": {
			typ: reflect.TypeFor[any](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeBytes))
				assert.NoError(t, enc.EncodeBytes([]byte{0x01, 0x02, 0x03}))
			},
			want:        []byte{0x01, 0x02, 0x03},
			expectedErr: nil,
		},
		"should successfully decode interface with Pkl List": {
			typ: reflect.TypeFor[any](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeList))
				assert.NoError(t, enc.EncodeArrayLen(1))
				assert.NoError(t, enc.EncodeString("item"))
			},
			want:        []any{"item"},
			expectedErr: nil,
		},
		"should successfully decode interface with Pkl Set": {
			typ: reflect.TypeFor[any](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeSet))
				assert.NoError(t, enc.EncodeArrayLen(1))
				assert.NoError(t, enc.EncodeString("x"))
			},
			want:        map[any]any{"x": empty},
			expectedErr: nil,
		},
		"should successfully decode interface with Pkl Map": {
			typ: reflect.TypeFor[any](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeMap))
				assert.NoError(t, enc.EncodeMapLen(1))
				assert.NoError(t, enc.EncodeString("a"))
				assert.NoError(t, enc.EncodeString("b"))
			},
			want:        map[any]any{"a": "b"},
			expectedErr: nil,
		},
		"should return error for unsupported float32 type": {
			typ: reflect.TypeFor[float32](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeFloat32(float32(0)))
			},
			expectedErr: &InternalError{
				err: fmt.Errorf("encountered unexpected Go kind while decoding: float32"),
			},
		},
		"should return error for invalid slice code": {
			typ: reflect.TypeFor[[]string](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codePair))
				assert.NoError(t, enc.EncodeString("key"))
				assert.NoError(t, enc.EncodeString("value"))
			},
			expectedErr: fmt.Errorf("invalid code for slices: %d. Expected %d or %d", codePair, codeList, codeListing),
		},
		"should return error for invalid map code": {
			typ: reflect.TypeFor[map[string]string](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codePair))
				assert.NoError(t, enc.EncodeString("key"))
				assert.NoError(t, enc.EncodeString("value"))
			},
			expectedErr: fmt.Errorf("invalid code for maps: %d", codePair),
		},
		"should return error when decoding an object into a slice": {
			typ: reflect.TypeFor[[]string](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				encodeDynamic(t, enc)
			},
			expectedErr: errors.New("cannot decode Pkl value of type `Dynamic` into Go type `[]string`"),
		},
		"should return error when decoding an object into a map": {
			typ:         reflect.TypeFor[map[string]string](),
			data:        encodeNameAndPort,
			expectedErr: errors.New("cannot decode Pkl value of type `Server` into Go type `map[string]string`"),
		},
		"should return error for unknown object code on interface": {
			typ: reflect.TypeFor[any](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(0x7F)) // a fake unknown code
			},
			expectedErr: &InternalError{
				err: fmt.Errorf("encountered unknown object code: %#02x", 0x7F),
			},
		},
		"should successfully decode typed class instance into interface{} as Object": {
			typ: reflect.TypeFor[any](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				// Encode a typed class instance (e.g. authBasic.Config#AuthorizedUser)
				// Same structure as Dynamic but with a custom class name and module URI
				assert.NoError(t, enc.EncodeArrayLen(4))
				assert.NoError(t, enc.EncodeInt(codeObject))
				assert.NoError(t, enc.EncodeString("authBasic.Config#AuthorizedUser"))
				assert.NoError(t, enc.EncodeString("projectpackage://pkg.pkl-lang.org/authBasic/config@1.0.0#/Config.pkl"))
				// members array with 2 properties
				assert.NoError(t, enc.EncodeArrayLen(2))
				// property: username
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codeObjectMemberProperty))
				assert.NoError(t, enc.EncodeString("username"))
				assert.NoError(t, enc.EncodeString("alice"))
				// property: password
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codeObjectMemberProperty))
				assert.NoError(t, enc.EncodeString("password"))
				assert.NoError(t, enc.EncodeString("$2a$10$hashedpassword"))
			},
			want: Object{
				ModuleUri:  "projectpackage://pkg.pkl-lang.org/authBasic/config@1.0.0#/Config.pkl",
				Name:       "authBasic.Config#AuthorizedUser",
				Properties: map[string]any{"username": "alice", "password": "$2a$10$hashedpassword"},
				Entries:    map[any]any{},
				Elements:   []any{},
			},
			expectedErr: nil,
		},
		"should successfully decode Url into url.URL": {
			typ: reflect.TypeFor[url.URL](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				encodeUrl(t, enc, "https://example.com/a%20b?q=1#f")
			},
			want: url.URL{Scheme: "https", Host: "example.com", Path: "/a b", RawQuery: "q=1", Fragment: "f"},
		},
		"should successfully decode Url into *url.URL": {
			typ: reflect.TypeFor[*url.URL](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				encodeUrl(t, enc, "/foo")
			},
			want: &url.URL{Path: "/foo"},
		},
		"should successfully decode Url into interface as url.URL": {
			typ: reflect.TypeFor[any](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				encodeUrl(t, enc, "mailto:user@example.com")
			},
			want: url.URL{Scheme: "mailto", Opaque: "user@example.com"},
		},
		"should successfully decode Url into interface with a registered schema": {
			typ:     reflect.TypeFor[any](),
			schemas: map[string]reflect.Type{"pkl.net#Url": reflect.TypeFor[urlStruct]()},
			data: func(t *testing.T, enc *msgpack.Encoder) {
				encodeUrl(t, enc, "https://example.com")
			},
			want: urlStruct{StringValue: "https://example.com"},
		},
		"should successfully decode Url into Object": {
			typ: reflect.TypeFor[Object](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				encodeUrl(t, enc, "https://example.com")
			},
			want: Object{
				ModuleUri:  "pkl:net",
				Name:       "pkl.net#Url",
				Properties: map[string]any{"stringValue": "https://example.com"},
				Entries:    map[any]any{},
				Elements:   []any{},
			},
		},
		"should successfully decode Uri into url.URL": {
			typ: reflect.TypeFor[url.URL](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeString("https://example.com/a%20b?q=1#f"))
			},
			want: url.URL{Scheme: "https", Host: "example.com", Path: "/a b", RawQuery: "q=1", Fragment: "f"},
		},
		"should successfully decode Uri into *url.URL": {
			typ: reflect.TypeFor[*url.URL](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeString("mailto:user@example.com"))
			},
			want: &url.URL{Scheme: "mailto", Opaque: "user@example.com"},
		},
		"should not parse a string decoded into an interface": {
			typ: reflect.TypeFor[any](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeString("https://example.com"))
			},
			want: "https://example.com",
		},
		"should return error for Uri that url.Parse rejects": {
			typ: reflect.TypeFor[*url.URL](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeString("https://example.com/%zz"))
			},
			expectedErr: errors.New("unable to decode `pkl.base#Uri` into `url.URL`: parse \"https://example.com/%zz\": invalid URL escape \"%zz\""),
		},
		"should return error for Url that url.Parse rejects": {
			typ: reflect.TypeFor[*url.URL](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				encodeUrl(t, enc, "http://[v1.fe80::a+en1]/")
			},
			expectedErr: errors.New("unable to decode `pkl.net#Url` into `url.URL`: parse \"http://[v1.fe80::a+en1]/\": invalid host: ParseAddr(\"v1.fe80::a+en1\"): unexpected character (at \"v1.fe80::a+en1\")"),
		},
		"should return error for Url without stringValue": {
			typ: reflect.TypeFor[*url.URL](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(4))
				assert.NoError(t, enc.EncodeInt(codeObject))
				assert.NoError(t, enc.EncodeString("pkl.net#Url"))
				assert.NoError(t, enc.EncodeString("pkl:net"))
				assert.NoError(t, enc.EncodeArrayLen(0))
			},
			expectedErr: &InternalError{
				err: errors.New("expected property `stringValue` of type `string` on `pkl.net#Url`"),
			},
		},
		"should return error for other object decoded into url.URL": {
			typ: reflect.TypeFor[url.URL](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(4))
				assert.NoError(t, enc.EncodeInt(codeObject))
				assert.NoError(t, enc.EncodeString("foo#Bar"))
				assert.NoError(t, enc.EncodeString("file:///foo.pkl"))
				assert.NoError(t, enc.EncodeArrayLen(0))
			},
			expectedErr: errors.New("cannot decode Pkl value of type `foo#Bar` into Go type `url.URL`"),
		},
		"should ignore an unexported field that matches a property name": {
			typ:  reflect.TypeFor[unexportedFieldStruct](),
			data: encodeNameAndPort,
			want: unexportedFieldStruct{Name: "web"},
		},
		"should decode the exported fields of an embedded unexported struct": {
			typ:  reflect.TypeFor[embeddedUnexportedStruct](),
			data: encodeNameAndPort,
			want: embeddedUnexportedStruct{embeddedBase: embeddedBase{Name: "web"}, Port: 8080},
		},
		"should ignore an embedded pointer to an unexported struct": {
			typ:  reflect.TypeFor[embeddedUnexportedPointer](),
			data: encodeNameAndPort,
			want: embeddedUnexportedPointer{Port: 8080},
		},
		"should return error for struct with unknown code": {
			typ: reflect.TypeFor[dummyStruct](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(0x7F))
			},
			expectedErr: fmt.Errorf("code %#02x cannot be decoded into a struct", 0x7F),
		},
		"should return error for Dynamic object in a slice of structs": {
			typ: reflect.TypeFor[[]dummyStruct](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeListing))
				assert.NoError(t, enc.EncodeArrayLen(1))
				encodeDynamic(t, enc)
			},
			expectedErr: errors.New("unable to assign or convert value of type `pkl.Object` to type `pkl.dummyStruct`"),
		},
		"should return error for Dynamic object in a map of structs": {
			typ: reflect.TypeFor[map[string]dummyStruct](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeMapping))
				assert.NoError(t, enc.EncodeMapLen(1))
				assert.NoError(t, enc.EncodeString("web"))
				encodeDynamic(t, enc)
			},
			expectedErr: errors.New("unable to assign or convert value of type `pkl.Object` to type `pkl.dummyStruct`"),
		},
		"should return error for Dynamic object in a set of structs": {
			typ: reflect.TypeFor[map[dummyStruct]struct{}](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeSet))
				assert.NoError(t, enc.EncodeArrayLen(1))
				encodeDynamic(t, enc)
			},
			expectedErr: errors.New("unable to assign or convert value of type `pkl.Object` to type `pkl.dummyStruct`"),
		},
		"should return error for Duration in a pair of structs": {
			typ: reflect.TypeFor[Pair[string, dummyStruct]](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codePair))
				assert.NoError(t, enc.EncodeString("web"))
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codeDuration))
				assert.NoError(t, enc.EncodeFloat64(5))
				assert.NoError(t, enc.EncodeString("s"))
			},
			expectedErr: errors.New("unable to assign or convert value of type `pkl.Duration` to type `pkl.dummyStruct`"),
		},
		"should return error for Dynamic object as the domain of a Reference to a struct": {
			typ: reflect.TypeFor[Reference[dummyStruct]](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(4))
				assert.NoError(t, enc.EncodeInt(codeReference))
				encodeDynamic(t, enc)
				assert.NoError(t, enc.EncodeNil())
				assert.NoError(t, enc.EncodeArrayLen(0))
			},
			expectedErr: errors.New("unable to assign or convert value of type `pkl.Object` to type `pkl.dummyStruct`"),
		},
		"should return error for a List key in a Map": {
			typ: reflect.TypeFor[map[any]string](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeMap))
				assert.NoError(t, enc.EncodeMapLen(1))
				encodeList(t, enc, codeList)
				assert.NoError(t, enc.EncodeString("a"))
			},
			expectedErr: errors.New("cannot use value of type `[]interface {}` as a map key"),
		},
		"should return error for a List key in a Map decoded into interface": {
			typ: reflect.TypeFor[any](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeMap))
				assert.NoError(t, enc.EncodeMapLen(1))
				encodeList(t, enc, codeList)
				assert.NoError(t, enc.EncodeString("a"))
			},
			expectedErr: errors.New("cannot use value of type `[]interface {}` as a map key"),
		},
		"should return error for a List in a Set decoded into interface": {
			typ: reflect.TypeFor[any](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(2))
				assert.NoError(t, enc.EncodeInt(codeSet))
				assert.NoError(t, enc.EncodeArrayLen(1))
				encodeList(t, enc, codeList)
			},
			expectedErr: errors.New("cannot use value of type `[]interface {}` as a map key"),
		},
		"should return error for a Listing key in a Dynamic object": {
			typ: reflect.TypeFor[any](),
			data: func(t *testing.T, enc *msgpack.Encoder) {
				assert.NoError(t, enc.EncodeArrayLen(4))
				assert.NoError(t, enc.EncodeInt(codeObject))
				assert.NoError(t, enc.EncodeString("Dynamic"))
				assert.NoError(t, enc.EncodeString("pkl:base"))
				assert.NoError(t, enc.EncodeArrayLen(1))
				assert.NoError(t, enc.EncodeArrayLen(3))
				assert.NoError(t, enc.EncodeInt(codeObjectMemberEntry))
				encodeList(t, enc, codeListing)
				assert.NoError(t, enc.EncodeString("a"))
			},
			expectedErr: errors.New("cannot use value of type `[]interface {}` as a map key"),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			enc := msgpack.NewEncoder(&buf)
			if tc.data != nil {
				tc.data(t, enc)
			}
			d := newDecoder(buf.Bytes(), tc.schemas)

			got, err := d.Decode(tc.typ)
			if tc.expectedErr != nil {
				assert.Nil(t, got)
				assert.EqualError(t, err, tc.expectedErr.Error())
				return
			}
			assert.Nil(t, err)
			assert.Equal(t, tc.want, got.Interface())
		})
	}
}

// encodeUrl encodes a `pkl.net#Url` with only its `stringValue` property, the only one that the
// decoder reads.
func encodeUrl(t *testing.T, enc *msgpack.Encoder, stringValue string) {
	assert.NoError(t, enc.EncodeArrayLen(4))
	assert.NoError(t, enc.EncodeInt(codeObject))
	assert.NoError(t, enc.EncodeString("pkl.net#Url"))
	assert.NoError(t, enc.EncodeString("pkl:net"))
	assert.NoError(t, enc.EncodeArrayLen(1))
	assert.NoError(t, enc.EncodeArrayLen(3))
	assert.NoError(t, enc.EncodeInt(codeObjectMemberProperty))
	assert.NoError(t, enc.EncodeString("stringValue"))
	assert.NoError(t, enc.EncodeString(stringValue))
}

// encodeList encodes `List(1)`, or `new Listing { 1 }` when code is codeListing.
func encodeList(t *testing.T, enc *msgpack.Encoder, code int) {
	assert.NoError(t, enc.EncodeArrayLen(2))
	assert.NoError(t, enc.EncodeInt(int64(code)))
	assert.NoError(t, enc.EncodeArrayLen(1))
	assert.NoError(t, enc.EncodeInt(1))
}

// encodeDynamic encodes `new Dynamic { name = "web" }`.
func encodeDynamic(t *testing.T, enc *msgpack.Encoder) {
	assert.NoError(t, enc.EncodeArrayLen(4))
	assert.NoError(t, enc.EncodeInt(codeObject))
	assert.NoError(t, enc.EncodeString("Dynamic"))
	assert.NoError(t, enc.EncodeString("pkl:base"))
	assert.NoError(t, enc.EncodeArrayLen(1))
	assert.NoError(t, enc.EncodeArrayLen(3))
	assert.NoError(t, enc.EncodeInt(codeObjectMemberProperty))
	assert.NoError(t, enc.EncodeString("name"))
	assert.NoError(t, enc.EncodeString("web"))
}

func TestUnmarshalTimeDurationField(t *testing.T) {
	// `timeout = 5.s` in module `Config`, encoded the way the Pkl server sends it.
	var buf bytes.Buffer
	enc := msgpack.NewEncoder(&buf)
	assert.NoError(t, enc.EncodeArrayLen(4))
	assert.NoError(t, enc.EncodeInt(codeObject))
	assert.NoError(t, enc.EncodeString("Config"))
	assert.NoError(t, enc.EncodeString("file:///config.pkl"))
	assert.NoError(t, enc.EncodeArrayLen(1))
	assert.NoError(t, enc.EncodeArrayLen(3))
	assert.NoError(t, enc.EncodeInt(codeObjectMemberProperty))
	assert.NoError(t, enc.EncodeString("timeout"))
	assert.NoError(t, enc.EncodeArrayLen(3))
	assert.NoError(t, enc.EncodeInt(codeDuration))
	assert.NoError(t, enc.EncodeFloat64(5))
	assert.NoError(t, enc.EncodeString("s"))

	var pklDuration struct {
		Timeout Duration `pkl:"timeout"`
	}
	assert.NoError(t, Unmarshal(buf.Bytes(), &pklDuration))
	assert.Equal(t, Duration{Value: 5, Unit: Second}, pklDuration.Timeout)

	var goDuration struct {
		Timeout time.Duration `pkl:"timeout"`
	}
	assert.NoError(t, Unmarshal(buf.Bytes(), &goDuration))
	assert.Equal(t, 5*time.Second, goDuration.Timeout)
}

func TestUnmarshalMismatchedType(t *testing.T) {
	type server struct {
		Name string `pkl:"name"`
	}

	var dynamic bytes.Buffer
	encodeDynamic(t, msgpack.NewEncoder(&dynamic))
	var res server
	assert.EqualError(t, Unmarshal(dynamic.Bytes(), &res), "unable to assign or convert value of type `pkl.Object` to type `pkl.server`")

	// `5.s`
	var duration bytes.Buffer
	enc := msgpack.NewEncoder(&duration)
	assert.NoError(t, enc.EncodeArrayLen(3))
	assert.NoError(t, enc.EncodeInt(codeDuration))
	assert.NoError(t, enc.EncodeFloat64(5))
	assert.NoError(t, enc.EncodeString("s"))
	assert.EqualError(t, Unmarshal(duration.Bytes(), &res), "unable to assign or convert value of type `pkl.Duration` to type `pkl.server`")
}
