//===----------------------------------------------------------------------===//
// Copyright © 2024-2025 Apple Inc. and the Pkl project authors. All rights reserved.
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
	"fmt"
	"math"
	"reflect"

	"github.com/vmihailenco/msgpack/v5/msgpcode"
)

func (d *decoder) decodeBool() (*reflect.Value, error) {
	b, err := d.dec.DecodeBool()
	if err != nil {
		return nil, err
	}
	ret := reflect.ValueOf(b)
	return &ret, nil
}

func (d *decoder) decodeString() (*reflect.Value, error) {
	b, err := d.dec.DecodeString()
	if err != nil {
		return nil, err
	}
	ret := reflect.ValueOf(b)
	return &ret, nil
}

func (d *decoder) decodeInteger(typ reflect.Type) (*reflect.Value, error) {
	code, err := d.dec.PeekCode()
	if err != nil {
		return nil, err
	}

	ret := reflect.New(typ).Elem()
	var magnitude uint64
	if code == msgpcode.Uint64 {
		// Reading a full-width unsigned value as int64 would wrap before we can check its range.
		magnitude, err = d.dec.DecodeUint64()
		if err != nil {
			return nil, err
		}
	} else {
		number, err := d.dec.DecodeInt64()
		if err != nil {
			return nil, err
		}
		if number < 0 {
			if !ret.CanInt() || ret.OverflowInt(number) {
				return nil, fmt.Errorf("%d is out of range for %s", number, typ)
			}
			ret.SetInt(number)
			return &ret, nil
		}
		magnitude = uint64(number)
	}

	if ret.CanInt() {
		if magnitude > math.MaxInt64 || ret.OverflowInt(int64(magnitude)) {
			return nil, fmt.Errorf("%d is out of range for %s", magnitude, typ)
		}
		ret.SetInt(int64(magnitude))
	} else {
		if ret.OverflowUint(magnitude) {
			return nil, fmt.Errorf("%d is out of range for %s", magnitude, typ)
		}
		ret.SetUint(magnitude)
	}
	return &ret, nil
}

func (d *decoder) decodeFloat64() (*reflect.Value, error) {
	c, err := d.dec.PeekCode()
	if err != nil {
		return nil, err
	}
	switch c {
	// We translate `pkl.Number` to float64 in Go.
	// The messagepack encoding for `pkl.Number` may either be an Int64 or a Float64.
	case msgpcode.Int64:
		b, err := d.dec.DecodeInt64()
		if err != nil {
			return nil, err
		}
		ret := reflect.ValueOf(float64(b))
		return &ret, nil
	default:
		b, err := d.dec.DecodeFloat64()
		if err != nil {
			return nil, err
		}
		ret := reflect.ValueOf(b)
		return &ret, nil
	}
}
