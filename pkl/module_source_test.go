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

package pkl

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_PathSource(t *testing.T) {
	src := FileSource("/usr/local/myfile.pkl")
	assert.Equal(t, "file:///usr/local/myfile.pkl", src.Uri.String())
	src = FileSource("/usr", "local", "lib", "myotherfile.pkl")
	assert.Equal(t, "file:///usr/local/lib/myotherfile.pkl", src.Uri.String())
}

func TestFileSourceWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows file paths")
	}

	src := FileSource(`C:\project\config`, "my file#.pkl")
	assert.Equal(t, "file:///C:/project/config/my%20file%23.pkl", src.Uri.String())

	wd, err := os.Getwd()
	assert.NoError(t, err)
	src = FileSource("config", "foo.pkl")
	assert.Equal(t, "/"+filepath.ToSlash(filepath.Join(wd, "config", "foo.pkl")), src.Uri.Path)
}
