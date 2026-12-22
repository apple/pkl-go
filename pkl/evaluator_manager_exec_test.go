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

//go:build !libpkl

package pkl

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apple/pkl-go/pkl/internal"
	"github.com/stretchr/testify/assert"
)

func TestNewProjectEvaluatorDoesNotSpawnExtraProcesses(t *testing.T) {
	dir := t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "PklProject"), []byte(`amends "pkl:project"`), 0o644))
	output := &strings.Builder{}
	internal.DebugEnabled = true
	internal.DebugOutput = output
	defer func() {
		internal.DebugEnabled = false
		internal.DebugOutput = os.Stderr
	}()

	manager := NewEvaluatorManager()
	var evs []Evaluator
	for i := 0; i < 3; i++ {
		ev, err := manager.NewProjectEvaluator(t.Context(), &url.URL{Scheme: "file", Path: dir}, PreconfiguredOptions)
		assert.NoError(t, err)
		evs = append(evs, ev)
	}
	assert.NoError(t, manager.Close())

	assert.Equal(t, strings.Count(output.String(), "Spawning command"), 2)
}

func TestEvaluatorManager_NewEvaluatorStartFailure(t *testing.T) {
	manager := NewEvaluatorManagerWithCommand([]string{filepath.Join(t.TempDir(), "missing-pkl")})

	ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions)
	assert.Nil(t, ev)
	assert.ErrorIs(t, err, os.ErrNotExist)

	// Closing the manager previously waited for the process that never started, and then
	// panicked when trying to kill it.
	assert.NoError(t, manager.Close())
}

func TestEvaluatorManager_NewEvaluatorAfterStartFailure(t *testing.T) {
	pklExec, hasPklExec := os.LookupEnv("PKL_EXEC")
	t.Setenv("PKL_EXEC", filepath.Join(t.TempDir(), "missing-pkl"))
	manager := NewEvaluatorManager()
	defer func() {
		assert.NoError(t, manager.Close())
	}()

	_, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions)
	assert.ErrorIs(t, err, os.ErrNotExist)

	if hasPklExec {
		t.Setenv("PKL_EXEC", pklExec)
	} else {
		assert.NoError(t, os.Unsetenv("PKL_EXEC"))
	}

	// A failed start must not close the manager; it can start Pkl once the executable is available.
	ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions)
	if assert.NoError(t, err) {
		out, err := ev.EvaluateOutputText(context.Background(), TextSource("foo = 1"))
		assert.NoError(t, err)
		assert.Equal(t, "foo = 1\n", out)
	}
}
