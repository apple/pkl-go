//===----------------------------------------------------------------------===//
// Copyright © 2024-2026 Apple Inc. and the Pkl project authors. All rights reserved.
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

//go:build !libpkl

package pkl

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/apple/pkl-go/pkl/internal"
	"github.com/apple/pkl-go/pkl/internal/msgapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vmihailenco/msgpack/v5"
)

const (
	externalReaderTest1 = `
import "pkl:test"

fib5 = read("fib:5").text.toInt()
fib10 = read("fib:10").text.toInt()
fib100 = read("fib:20").text.toInt()

fibErrA = test.catch(() -> read("fib:%20"))
fibErrB = test.catch(() -> read("fib:abc"))
fibErrC = test.catch(() -> read("fib:-10"))
`
	externalReaderTest2 = `
import "pkl:test"

fibNullable0 = read?("fib:0")?.text
fibErrNotFound = test.catchOrNull(() -> read("fib:0").text)
`
)

func TestExternalReaderE2E(t *testing.T) {
	manager := NewEvaluatorManager()
	defer func() { _ = manager.Close() }()
	version, err := manager.(*evaluatorManager).getVersion()
	if err != nil {
		t.Fatal(err)
	}
	if internal.PklVersion0_27.IsGreaterThan(version) {
		t.SkipNow()
	}

	tempDir := t.TempDir()
	writeFile(t, tempDir+"/test.pkl", externalReaderTest1)

	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		panic("can't find caller")
	}
	projectRoot := filepath.Join(filepath.Dir(filename), "../cmd/internal/test-external-reader/test-external-reader.go")

	evaluator, err := manager.NewEvaluator(
		context.Background(),
		PreconfiguredOptions,
		WithExternalResourceReader("fib", ExternalReader{
			Executable: "go",
			Arguments:  []string{"run", projectRoot},
		}),
	)
	if !assert.NoError(t, err) {
		return
	}

	output, err := evaluator.EvaluateOutputText(context.Background(), FileSource(tempDir+"/test.pkl"))
	assert.NoError(t, err)
	assert.Equal(t, output, `fib5 = 5
fib10 = 55
fib100 = 6765
fibErrA = "I/O error reading resource `+"`fib:%20`"+`. IOException: input uri must be in format fib:<positive integer>: strconv.Atoi: parsing \"%20\": invalid syntax"
fibErrB = "I/O error reading resource `+"`fib:abc`"+`. IOException: input uri must be in format fib:<positive integer>: strconv.Atoi: parsing \"abc\": invalid syntax"
fibErrC = "I/O error reading resource `+"`fib:-10`"+`. IOException: input uri must be in format fib:<positive integer>: non-positive value"
`)
}

func TestExternalReaderNotFound(t *testing.T) {
	manager := NewEvaluatorManager()
	defer func() { _ = manager.Close() }()
	version, err := manager.(*evaluatorManager).getVersion()
	if err != nil {
		t.Fatal(err)
	}
	if internal.PklVersion0_27.IsGreaterThan(version) {
		t.SkipNow()
	}

	tempDir := t.TempDir()
	writeFile(t, tempDir+"/test.pkl", externalReaderTest2)

	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		panic("can't find caller")
	}
	projectRoot := filepath.Join(filepath.Dir(filename), "../cmd/internal/test-external-reader/test-external-reader.go")

	evaluator, err := manager.NewEvaluator(
		context.Background(),
		PreconfiguredOptions,
		WithExternalResourceReader("fib", ExternalReader{
			Executable: "go",
			Arguments:  []string{"run", projectRoot},
		}),
	)
	if !assert.NoError(t, err) {
		return
	}

	output, err := evaluator.EvaluateOutputText(context.Background(), FileSource(tempDir+"/test.pkl"))
	assert.NoError(t, err)
	if internal.PklVersion0_31_1.IsGreaterThan(version) {
		assert.Equal(t, output, `fibNullable0 = ""
fibErrNotFound = null
`)
	} else {
		assert.Equal(t, output, `fibNullable0 = null
fibErrNotFound = "Cannot find resource `+"`fib:0`"+`."
`)
	}
}

func TestExternalReaderEndOfInput(t *testing.T) {
	// InitializeResourceReader for an unregistered scheme still requires a response.
	request, err := msgpack.Marshal([]any{0x30, map[string]any{"requestId": 7, "scheme": "missing"}})
	require.NoError(t, err)
	response, err := (&msgapi.InitializeResourceReaderResponse{RequestId: 7}).ToMsgPack()
	require.NoError(t, err)
	closeMessage, err := msgpack.Marshal([]any{0x32, map[string]any{}})
	require.NoError(t, err)

	for _, tc := range []struct {
		name  string
		input []byte
		want  []byte
	}{
		{"empty", nil, nil},
		{"last response", request, response},
		{"close after request", append(request, closeMessage...), response},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			client, err := NewExternalReaderClient(WithExternalClientStreams(bytes.NewReader(tc.input), &output))
			require.NoError(t, err)
			defer client.Close()
			done := make(chan error, 1)
			go func() { done <- client.Run() }()
			select {
			case err := <-done:
				require.NoError(t, err)
				assert.Equal(t, tc.want, output.Bytes())
			case <-time.After(5 * time.Second):
				t.Fatal("Run did not return after the request stream ended")
			}
		})
	}

	t.Run("write error", func(t *testing.T) {
		reader, writer := io.Pipe()
		require.NoError(t, reader.Close())
		defer writer.Close()
		client, err := NewExternalReaderClient(WithExternalClientStreams(bytes.NewReader(request), writer))
		require.NoError(t, err)
		defer client.Close()
		var internalErr *InternalError
		require.ErrorAs(t, client.Run(), &internalErr)
		assert.ErrorIs(t, internalErr.err, io.ErrClosedPipe)
	})
}
