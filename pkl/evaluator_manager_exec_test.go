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
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/apple/pkl-go/pkl/internal"
	"github.com/apple/pkl-go/pkl/internal/msgapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

func TestEvaluatorManager_ChildExitDuringEvaluation(t *testing.T) {
	manager := NewEvaluatorManager()
	m := manager.(*evaluatorManager)
	ev, _, release, result := startBlockedEvaluation(t, manager)

	require.NoError(t, m.impl.(*execEvaluator).cmd.Process.Kill())

	assert.Error(t, waitForEvaluationError(t, result))
	select {
	case <-m.done:
	case <-time.After(30 * time.Second):
		t.Fatal("timed out waiting for the manager to notice that the child process exited")
	}

	// The reader finishes after the child process is gone. Handling its response must not panic.
	release()
	ev.(*evaluator).handleReadResource(&msgapi.ReadResource{EvaluatorId: ev.(*evaluator).evaluatorId, Uri: "blocked:x"})
	assert.NoError(t, manager.Close())
	_, err := ev.EvaluateExpressionRaw(context.Background(), TextSource("1"), "")
	assert.Error(t, err)
}

func TestExecEvaluator_ProcessExitsWithoutError(t *testing.T) {
	exe, err := os.Executable()
	require.NoError(t, err)
	e := &execEvaluator{
		cmd:         exec.Command(exe, "-test.run=^$"),
		closed:      make(chan error, 1),
		processDone: make(chan struct{}),
		stopped:     make(chan struct{}),
	}
	require.NoError(t, e.cmd.Start())
	e.listenForProcessClose()
	// Reported as an error, because the manager treats nil as an explicit close and could then wait
	// forever to close its evaluators.
	assert.Error(t, <-e.closed)
}
