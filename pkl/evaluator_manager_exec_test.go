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
