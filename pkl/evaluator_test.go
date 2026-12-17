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
	"context"
	"embed"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/apple/pkl-go/pkl/internal"
	"github.com/apple/pkl-go/pkl/internal/msgapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//go:embed test_fixtures/testfs/*
var testFs embed.FS

func setupProject(t *testing.T) *url.URL {
	tempDir := t.TempDir()
	_ = os.WriteFile(tempDir+"/PklProject", []byte(`
amends "pkl:Project"

dependencies {
  ["uri"] { uri = "package://pkg.pkl-lang.org/pkl-pantry/pkl.experimental.uri@1.0.3" }
}
`), 0o644)
	_ = os.WriteFile(tempDir+"/PklProject.deps.json", []byte(`
{
  "schemaVersion": 1,
  "resolvedDependencies": {
    "package://pkg.pkl-lang.org/pkl-pantry/pkl.experimental.uri@1": {
      "type": "remote",
      "uri": "projectpackage://pkg.pkl-lang.org/pkl-pantry/pkl.experimental.uri@1.0.3",
      "checksums": {
        "sha256": "0b1db5755fa0c7651d5c62e0d5ef8a9ed4ed6411fe31769d06714600162e1589"
      }
    }
  }
}
`), 0o644)
	_ = os.WriteFile(tempDir+"/main.pkl", []byte(`
import "@uri/URI.pkl"

uri = URI.parse("https://www.example.com").toString()
`), 0o644)
	return &url.URL{Scheme: "file", Path: tempDir}
}

func getOpenPort() int {
	addr, err := net.ResolveTCPAddr("tcp", "localhost:0")
	if err != nil {
		panic(err)
	}
	listener, err := net.ListenTCP("tcp", addr)
	if err != nil {
		panic(err)
	}
	defer func() { _ = listener.Close() }()
	addrStr := listener.Addr().String()
	parts := strings.Split(addrStr, ":")
	port, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		panic(err)
	}
	return port
}

func TestEvaluator(t *testing.T) {
	manager := NewEvaluatorManager()
	version, err := manager.(*evaluatorManager).getVersion()
	if err != nil {
		t.Fatal(err)
	}
	projectDir := setupProject(t)

	t.Run("EvaluateOutputText", func(t *testing.T) {
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions)
		if assert.NoError(t, err) {
			defer ev.Close()
			out, err := ev.EvaluateOutputText(context.Background(), TextSource("foo { bar = 1 }"))
			assert.NoError(t, err)
			assert.Equal(t, "foo {\n  bar = 1\n}\n", out)
			out, err = ev.EvaluateOutputText(context.Background(), TextSource("bar { baz = 2 }"))
			assert.NoError(t, err)
			assert.Equal(t, "bar {\n  baz = 2\n}\n", out)
			assert.NoError(t, ev.Close())
		}
	})

	t.Run("EvaluateOutputText - output format", func(t *testing.T) {
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, func(options *EvaluatorOptions) {
			options.OutputFormat = "yaml"
		})
		if assert.NoError(t, err) {
			out, err := ev.EvaluateOutputText(context.Background(), TextSource("foo { bar = 1 }"))
			assert.NoError(t, err)
			assert.Equal(t, "foo:\n  bar: 1\n", out)
		}
	})

	t.Run("EvaluateOutputBytes", func(t *testing.T) {
		if version.IsLessThan(internal.PklVersion0_29) {
			t.SkipNow()
		}
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions)
		if assert.NoError(t, err) {
			out, err := ev.EvaluateOutputBytes(context.Background(), TextSource("output { bytes = Bytes(1, 2, 3, 255) }"))
			assert.NoError(t, err)
			assert.Equal(t, []byte{1, 2, 3, 255}, out)
			assert.NoError(t, ev.Close())
		}
	})

	t.Run("EvaluateOutputFiles", func(t *testing.T) {
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions)
		if assert.NoError(t, err) {
			out, err := ev.EvaluateOutputFiles(context.Background(), TextSource(`output {
  files {
    ["foo.txt"] { text = "foo text" }
    ["bar.txt"] { text = "bar text" }
  }
}`))
			assert.NoError(t, err)
			assert.Equal(t, map[string]string{
				"foo.txt": "foo text",
				"bar.txt": "bar text",
			}, out)
			assert.NoError(t, ev.Close())
		}
	})

	t.Run("EvaluateOutputFilesBytes", func(t *testing.T) {
		if version.IsLessThan(internal.PklVersion0_29) {
			t.SkipNow()
		}
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions)
		if assert.NoError(t, err) {
			out, err := ev.EvaluateOutputFilesBytes(context.Background(), TextSource(`output {
  files {
    ["foo.txt"] { text = "foo text" }
    ["bar.txt"] { text = "bar text" }
  }
}`))
			assert.NoError(t, err)
			assert.Equal(
				t,
				map[string][]uint8{
					"bar.txt": {0x62, 0x61, 0x72, 0x20, 0x74, 0x65, 0x78, 0x74},
					"foo.txt": {0x66, 0x6f, 0x6f, 0x20, 0x74, 0x65, 0x78, 0x74},
				},
				out)
			assert.NoError(t, ev.Close())
		}
	})

	t.Run("EvaluateModule", func(t *testing.T) {
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions)
		if assert.NoError(t, err) {
			type MyModule struct {
				Foo string `pkl:"foo"`
				Bar int    `pkl:"bar"`
			}
			var m MyModule
			err = ev.EvaluateModule(context.Background(), TextSource(`
foo: String = "foo"
bar: Int = 5
`), &m)
			assert.NoError(t, err)
			assert.Equal(t, MyModule{Foo: "foo", Bar: 5}, m)
		}
	})

	t.Run("custom logger", func(t *testing.T) {
		s := &stubLogger{}
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, func(options *EvaluatorOptions) {
			options.Logger = s
		})
		if assert.NoError(t, err) {
			out, err := ev.EvaluateOutputText(context.Background(), TextSource("foo { bar = trace(\"bar\") }"))
			assert.NoError(t, err)
			assert.Equal(t, "foo {\n  bar = \"bar\"\n}\n", out)
			if assert.Len(t, s.traces, 1) {
				assert.Equal(t, s.traces[0], `"bar" = "bar"`)
			}
			assert.NoError(t, ev.Close())
		}
	})

	t.Run("custom resource reader", func(t *testing.T) {
		reader := &virtualResourceReader{
			scheme: "bird",
			read: func(u url.URL) ([]byte, error) {
				return []byte("caw"), nil
			},
		}
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, WithResourceReader(reader))
		if assert.NoError(t, err) {
			out, err := ev.EvaluateOutputText(context.Background(), TextSource(`foo = read("bird:crow").text`))
			assert.NoError(t, err)
			assert.Equal(t, "foo = \"caw\"\n", out)
			assert.NoError(t, ev.Close())
		}
	})

	// this test NPEs in pkl server before 0.27.0
	if !version.IsLessThan(internal.PklVersion0_27) {
		t.Run("custom resource not found", func(t *testing.T) {
			reader := &virtualResourceReader{
				scheme: "bird",
				read: func(u url.URL) ([]byte, error) {
					return nil, ResourceNotFound
				},
			}
			ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, WithResourceReader(reader))
			if assert.NoError(t, err) {
				out, err := ev.EvaluateOutputText(context.Background(), TextSource(`foo = read?("bird:crow")?.text`))
				assert.NoError(t, err)
				if internal.PklVersion0_31_1.IsGreaterThan(version) {
					assert.Equal(t, "foo = \"\"\n", out)
				} else {
					assert.Equal(t, "foo = null\n", out)
				}
				assert.NoError(t, ev.Close())
			}
		})
	}

	t.Run("custom resource reader with scheme containing regex control characters", func(t *testing.T) {
		reader := &virtualResourceReader{
			scheme: "foo+bar.baz",
			read: func(u url.URL) ([]byte, error) {
				return []byte("Hello, World!"), nil
			},
		}
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, WithResourceReader(reader))
		if assert.NoError(t, err) {
			out, err := ev.EvaluateOutputText(context.Background(), TextSource(`foo = read("foo+bar.baz:qux").text`))
			assert.NoError(t, err)
			assert.Equal(t, "foo = \"Hello, World!\"\n", out)
			assert.NoError(t, ev.Close())
		}
	})

	t.Run("custom resource reader error", func(t *testing.T) {
		reader := &virtualResourceReader{
			scheme: "bird",
			read: func(url url.URL) ([]byte, error) {
				return nil, fmt.Errorf("cannot find resource %s", &url)
			},
		}
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, WithResourceReader(reader))
		if assert.NoError(t, err) {
			out, err := ev.EvaluateOutputText(context.Background(), TextSource(`foo = read("bird:crow").text`))
			assert.Empty(t, out)
			assert.Error(t, err)
			assert.IsType(t, &EvalError{}, err)
			assert.NoError(t, ev.Close())
		}
	})

	t.Run("custom resource reader: globbing", func(t *testing.T) {
		reader := &virtualResourceReader{
			scheme: "bird",
			read: func(u url.URL) ([]byte, error) {
				switch u.Opaque {
				case "pigeon":
					return []byte("coo"), nil
				case "eagle":
					return []byte("screech"), nil
				default:
					return []byte("caw"), nil
				}
			},
			listElements: func(u url.URL) ([]PathElement, error) {
				return []PathElement{
					NewPathElement("pigeon", false),
					NewPathElement("eagle", false),
					NewPathElement("crow", false),
				}, nil
			},
			isGlobbable: true,
		}
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, WithResourceReader(reader))
		if assert.NoError(t, err) {
			out, err := ev.EvaluateOutputText(context.Background(), TextSource(`birds = read*("bird:*")`))
			assert.Nil(t, err)
			assert.Equal(t, `birds {
  ["bird:crow"] {
    uri = "bird:crow"
    text = "caw"
    base64 = "Y2F3"
  }
  ["bird:eagle"] {
    uri = "bird:eagle"
    text = "screech"
    base64 = "c2NyZWVjaA=="
  }
  ["bird:pigeon"] {
    uri = "bird:pigeon"
    text = "coo"
    base64 = "Y29v"
  }
}
`, out)
			assert.NoError(t, ev.Close())
		}
	})

	t.Run("custom resource reader: glob error", func(t *testing.T) {
		reader := &virtualResourceReader{
			scheme: "bird",
			read: func(u url.URL) ([]byte, error) {
				return nil, nil
			},
			listElements: func(u url.URL) ([]PathElement, error) {
				return nil, fmt.Errorf("something went wrong")
			},
			isGlobbable: true,
		}
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, WithResourceReader(reader))
		if assert.NoError(t, err) {
			out, err := ev.EvaluateOutputText(context.Background(), TextSource(`birds = read*("bird:*")`))
			assert.Empty(t, out)
			assert.Error(t, err, "IOException: something went wrong")
			assert.Zero(t, out)
			assert.NoError(t, ev.Close())
		}
	})

	t.Run("custom module reader", func(t *testing.T) {
		reader := &virtualModuleReader{
			scheme: "bird",
			read: func(u url.URL) (string, error) {
				return `foo = 1`, nil
			},
		}
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, WithModuleReader(reader))
		if assert.NoError(t, err) {
			out, err := ev.EvaluateOutputText(context.Background(), TextSource(`result = import("bird:crow").foo`))
			assert.NoError(t, err)
			assert.Equal(t, "result = 1\n", out)
			assert.NoError(t, ev.Close())
		}
	})

	t.Run("custom module reader error", func(t *testing.T) {
		reader := &virtualModuleReader{
			scheme: "bird",
			read: func(u url.URL) (string, error) {
				return "", fmt.Errorf("no idea where %s is", &u)
			},
		}
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, WithModuleReader(reader))
		if assert.NoError(t, err) {
			out, err := ev.EvaluateOutputText(context.Background(), TextSource(`result = import("bird:crow").foo`))
			assert.Empty(t, out)
			assert.Error(t, err)
			assert.Contains(t, err.Error(), "no idea where bird:crow is")
			assert.NoError(t, ev.Close())
		}
	})

	t.Run("custom module reader: triple-dot imports", func(t *testing.T) {
		reader := &virtualModuleReader{
			scheme:              "bird",
			isGlobbable:         true,
			hasHierarchicalUris: true,
			isLocal:             true,
			read: func(u url.URL) (string, error) {
				switch u.Path {
				case "/foo/bar/baz.pkl":
					return `res = import("...")`, nil
				case "/foo/baz.pkl":
					return "", errors.New("not here")
				case "/baz.pkl":
					return "bar = 1", nil
				default:
					t.FailNow()
				}
				return "", nil
			},
		}
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, WithModuleReader(reader))
		if assert.NoError(t, err) {
			out, err := ev.EvaluateOutputText(context.Background(), UriSource("bird:/foo/bar/baz.pkl"))
			assert.NoError(t, err)
			assert.Equal(t, `res {
  bar = 1
}
`, out)
		}
	})

	t.Run("custom module reader: globbing", func(t *testing.T) {
		reader := &virtualModuleReader{
			scheme:              "bird",
			isGlobbable:         true,
			hasHierarchicalUris: true,
			read: func(u url.URL) (string, error) {
				switch u.Path {
				case "/foo.pkl":
					return `res = 1`, nil
				case "/bar.pkl":
					return "res = 2", nil
				default:
					t.FailNow()
				}
				return "", nil
			},
			listElements: func(u url.URL) ([]PathElement, error) {
				assert.Equal(t, "/", u.Path)
				return []PathElement{
					NewPathElement("foo.pkl", false),
					NewPathElement("bar.pkl", false),
				}, nil
			},
		}
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, WithModuleReader(reader))
		if assert.NoError(t, err) {
			out, err := ev.EvaluateOutputText(context.Background(), TextSource(`res = import*("bird:/**.pkl")`))
			assert.NoError(t, err)
			assert.Equal(t, `res {
  ["bird:/bar.pkl"] {
    res = 2
  }
  ["bird:/foo.pkl"] {
    res = 1
  }
}
`, out)
		}
	})

	t.Run("custom module reader: glob error", func(t *testing.T) {
		reader := &virtualModuleReader{
			scheme:              "bird",
			isGlobbable:         true,
			hasHierarchicalUris: true,
			read: func(u url.URL) (string, error) {
				t.FailNow()
				return "", nil
			},
			listElements: func(u url.URL) ([]PathElement, error) {
				return nil, fmt.Errorf("i failed")
			},
		}
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, WithModuleReader(reader))
		if assert.NoError(t, err) {
			out, err := ev.EvaluateOutputText(context.Background(), TextSource(`res = import*("bird:/**.pkl")`))
			assert.Error(t, err)
			assert.Zero(t, out)
		}
	})

	t.Run("custom fs", func(t *testing.T) {
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, WithFs(testFs, "testfs"))
		if assert.NoError(t, err) {
			out, err := ev.EvaluateOutputText(context.Background(), UriSource("testfs:/test_fixtures/testfs/person.pkl"))
			assert.NoError(t, err)
			assert.Equal(t, `name = "Pidgeon"
age = 2
`, out)
			out, err = ev.EvaluateOutputText(context.Background(), UriSource("testfs:/test_fixtures/testfs/subdir/person.pkl"))
			assert.NoError(t, err)
			assert.Equal(t, `name = "Hawk"
age = 2
`, out)
			out, err = ev.EvaluateOutputText(context.Background(), TextSource(`result = import*("testfs:/**.pkl")`))
			assert.NoError(t, err)
			assert.Equal(t, `result {
  ["testfs:/test_fixtures/testfs/person.pkl"] {
    name = "Pidgeon"
    age = 2
  }
  ["testfs:/test_fixtures/testfs/subdir/person.pkl"] {
    name = "Hawk"
    age = 2
  }
}
`, out)
		}
	})

	t.Run("EvaluatorManager.NewProjectEvaluator", func(t *testing.T) {
		ev, err := manager.NewProjectEvaluator(context.Background(), projectDir, PreconfiguredOptions)
		if err != nil {
			t.Fatalf("%s", err)
		}
		defer func(ev Evaluator) {
			err := ev.Close()
			if err != nil {
				t.Fatalf("%s", err)
			}
		}(ev)
		mainPklFile := &ModuleSource{Uri: projectDir.JoinPath("./main.pkl")}
		out, err := ev.EvaluateOutputText(context.Background(), mainPklFile)
		assert.NoError(t, err)
		assert.Equal(t, "uri = \"https://www.example.com\"\n", out)
	})

	t.Run("evaluate after close", func(t *testing.T) {
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions)
		if assert.NoError(t, err) {
			assert.NoError(t, ev.Close())
			out, err := ev.EvaluateOutputText(context.Background(), TextSource("foo = 1"))
			assert.Empty(t, out)
			assert.Error(t, err, "evaluator is closed")
		}
	})

	t.Run("evaluate into legacy pointer-style types", func(t *testing.T) {
		type TestLegacyBar struct {
			Name string `pkl:"name"`
		}

		type TestLegacyType struct {
			SomeDuration *Duration             `pkl:"someDuration"`
			SomePair     *Pair[string, string] `pkl:"somePair"`
			Bar          *TestLegacyBar        `pkl:"bar"`
		}

		RegisterMapping("TestLegacyType", TestLegacyType{})
		RegisterMapping("TestLegacyType#Bar", TestLegacyBar{})
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions)
		if assert.NoError(t, err) {
			var out *TestLegacyType
			err = ev.EvaluateModule(context.Background(), TextSource(`
module TestLegacyType

someDuration = 5.min

somePair = Pair("one", "two")

bar = new Bar { name = "Hawk" } 

class Bar {
  name: String
}
`), &out)
			assert.NoError(t, err)
			assert.Equal(t, &TestLegacyType{
				SomeDuration: &Duration{5, Minute},
				SomePair:     &Pair[string, string]{"one", "two"},
				Bar: &TestLegacyBar{
					Name: "Hawk",
				},
			}, out)
		}
	})

	t.Run("concurrent evaluations", func(t *testing.T) {
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions)
		if err != nil {
			t.Fatal(err)
		}
		ch := make(chan string)
		for i := 0; i < 5; i++ {
			go func(j int) {
				res, _ := ev.EvaluateOutputText(context.Background(), TextSource(fmt.Sprintf("foo = %d", j)))
				ch <- res
			}(i)
		}

		var outputs []string
		for i := 0; i < 5; i++ {
			outputs = append(outputs, <-ch)
		}
		expected := []string{
			"foo = 0\n",
			"foo = 1\n",
			"foo = 2\n",
			"foo = 3\n",
			"foo = 4\n",
		}
		sort.Strings(outputs)
		assert.Equal(t, expected, outputs)
	})

	t.Run("concurrent new evaluators", func(t *testing.T) {
		cherr := make(chan error)
		ch := make(chan Evaluator)
		for i := 0; i < 5; i++ {
			go func() {
				ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions)
				if err != nil {
					cherr <- err
				}
				ch <- ev
			}()
		}
		for i := 0; i < 5; i++ {
			select {
			case err := <-cherr:
				t.Fatal(err)
			case ev := <-ch:
				err := ev.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
		}
	})

	t.Run("custom proxy options", func(t *testing.T) {
		version, err := manager.(*evaluatorManager).getVersion()
		if err != nil {
			t.Fatal(err)
		}
		if internal.PklVersion0_26.IsGreaterThan(version) {
			t.SkipNow()
		}
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, func(options *EvaluatorOptions) {
			options.Http = &Http{
				Proxy: &Proxy{
					Address: fmt.Sprintf("http://localhost:%d", getOpenPort()),
				},
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = ev.EvaluateOutputText(context.Background(), UriSource("https://example.com"))
		assert.ErrorContains(t, err, "ConnectException: Error connecting to host `example.com`")
	})

	t.Run("custom proxy options errors on Pkl 0.25", func(t *testing.T) {
		if version.IsGreaterThan(internal.PklVersion0_25) {
			t.SkipNow()
		}
		_, err = manager.NewEvaluator(context.Background(), PreconfiguredOptions, func(options *EvaluatorOptions) {
			options.Http = &Http{
				Proxy: &Proxy{
					Address: fmt.Sprintf("http://localhost:%d", getOpenPort()),
				},
			}
		})
		assert.ErrorContains(t, err, "http options are not supported on Pkl versions lower than 0.26")
	})

	t.Run("WithProjectEvaluatorSettings refuses to load module past configured root dir", func(t *testing.T) {
		if version.IsLessThan(internal.PklVersion0_32) {
			t.SkipNow()
		}

		tempDir := t.TempDir()
		projectFile := tempDir + "/PklProject"
		writeFile(t, projectFile, `amends "pkl:Project"

evaluatorSettings {
  rootDir = "."
}
`)
		projectEvaluator, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions)
		if err != nil {
			t.Fatal(err)
		}
		defer projectEvaluator.Close()
		project, err := LoadProjectFromEvaluator(context.Background(), projectEvaluator, FileSource(projectFile))
		if err != nil {
			t.Fatal(err)
		}
		evaluator, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, WithProjectEvaluatorSettings(project))
		if err != nil {
			t.Fatal(err)
		}
		defer evaluator.Close()
		_, err = evaluator.EvaluateOutputText(context.Background(), FileSource("/foo.txt"))
		if err == nil {
			t.Logf("Expected an error but didn't get any")
			t.FailNow()
		}
		assert.Contains(t, err.Error(), "it is not within the root directory")
	})

	t.Run("Evaluation with timeout", func(t *testing.T) {
		evaluator, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, func(options *EvaluatorOptions) {
			options.TimeoutSeconds = 1
		})
		//goland:noinspection GoUnhandledErrorResult
		defer evaluator.Close()
		if err != nil {
			t.Fatal(err)
		}
		src := TextSource("result = IntSeq(1, 3000000000).fold(0, (acc, n) -> acc + n)")
		_, err = evaluator.EvaluateOutputText(context.Background(), src)
		assert.Contains(t, err.Error(), "Evaluation timed out")
	})

	t.Run("external reader working dir", func(t *testing.T) {
		if version.IsLessThan(internal.PklVersion0_32) {
			t.SkipNow()
		}
		if runtime.GOOS == "windows" {
			// Java resolves a relative executable against the parent's working directory on Windows.
			t.SkipNow()
		}

		readerDir := t.TempDir()
		executable := "test-external-reader"
		_, filename, _, ok := runtime.Caller(0)
		if !ok {
			t.Fatal("can't find caller")
		}
		readerSource := filepath.Join(filepath.Dir(filename), "../cmd/internal/test-external-reader")
		build := exec.Command("go", "build", "-o", filepath.Join(readerDir, executable), readerSource)
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("failed to build test external reader: %s\n%s", err, out)
		}

		// The executable is relative, so Pkl can only find it if it honors the working directory.
		ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, WithExternalResourceReader("fib", ExternalReader{
			Executable: "./" + executable,
			WorkingDir: readerDir,
		}))
		if err != nil {
			t.Fatal(err)
		}
		out, err := ev.EvaluateOutputText(context.Background(), TextSource(`fib10 = read("fib:10").text.toInt()`))
		assert.NoError(t, err)
		assert.Equal(t, "fib10 = 55\n", out)
		assert.NoError(t, ev.Close())
	})

	t.Cleanup(func() {
		assert.NoError(t, manager.Close())
	})
}

func TestNewProjectEvaluator(t *testing.T) {
	projectDir := setupProject(t)
	ev, err := NewProjectEvaluator(context.Background(), projectDir, PreconfiguredOptions)
	if assert.NoError(t, err) {
		out, err := ev.EvaluateOutputText(context.Background(), &ModuleSource{Uri: projectDir.JoinPath("main.pkl")})
		assert.NoError(t, err)
		assert.Equal(t, "uri = \"https://www.example.com\"\n", out)
	}
}

type stubLogger struct {
	traces []string
	warns  []string
}

func (s *stubLogger) Trace(message string, _ string) {
	s.traces = append(s.traces, message)
}

func (s *stubLogger) Warn(message string, _ string) {
	s.warns = append(s.warns, message)
}

var _ Logger = (*stubLogger)(nil)

type virtualResourceReader struct {
	scheme              string
	isGlobbable         bool
	hasHierarchicalUris bool
	read                func(u url.URL) ([]byte, error)
	listElements        func(u url.URL) ([]PathElement, error)
}

func (v virtualResourceReader) IsGlobbable() bool {
	return v.isGlobbable
}

func (v virtualResourceReader) HasHierarchicalUris() bool {
	return v.hasHierarchicalUris
}

func (v virtualResourceReader) ListElements(u url.URL) ([]PathElement, error) {
	return v.listElements(u)
}

func (v virtualResourceReader) Scheme() string {
	return v.scheme
}

func (v virtualResourceReader) Read(u url.URL) ([]byte, error) {
	return v.read(u)
}

var _ ResourceReader = (*virtualResourceReader)(nil)

type virtualModuleReader struct {
	scheme              string
	isGlobbable         bool
	isLocal             bool
	hasHierarchicalUris bool
	read                func(u url.URL) (string, error)
	listElements        func(u url.URL) ([]PathElement, error)
}

func (v virtualModuleReader) IsGlobbable() bool {
	return v.isGlobbable
}

func (v virtualModuleReader) HasHierarchicalUris() bool {
	return v.hasHierarchicalUris
}

func (v virtualModuleReader) IsLocal() bool {
	return v.isLocal
}

func (v virtualModuleReader) ListElements(u url.URL) ([]PathElement, error) {
	return v.listElements(u)
}

func (v virtualModuleReader) Scheme() string {
	return v.scheme
}

func (v virtualModuleReader) Read(u url.URL) (string, error) {
	return v.read(u)
}

var _ ModuleReader = (*virtualModuleReader)(nil)

func TestEvaluateAfterClose(t *testing.T) {
	manager := NewEvaluatorManager()
	err := manager.Close()
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.NewEvaluator(context.Background(), PreconfiguredOptions)
	assert.Error(t, err, "evaluator is closed")
}

// newBlockingResourceReader returns a resource reader for the "blocked" scheme.
// Reading from it signals started, and then blocks until release is called.
func newBlockingResourceReader() (reader ResourceReader, started <-chan struct{}, release func()) {
	startedCh := make(chan struct{})
	releaseCh := make(chan struct{})
	var startOnce, releaseOnce sync.Once
	reader = virtualResourceReader{
		scheme: "blocked",
		read: func(_ url.URL) ([]byte, error) {
			startOnce.Do(func() { close(startedCh) })
			<-releaseCh
			return []byte("done"), nil
		},
	}
	return reader, startedCh, func() { releaseOnce.Do(func() { close(releaseCh) }) }
}

// startBlockedEvaluation starts an evaluation that does not finish until release is called.
// The returned channel receives the result of the evaluation.
func startBlockedEvaluation(t *testing.T, manager EvaluatorManager) (ev Evaluator, started <-chan struct{}, release func(), result <-chan error) {
	t.Helper()
	reader, started, release := newBlockingResourceReader()
	t.Cleanup(release)
	ev, err := manager.NewEvaluator(context.Background(), PreconfiguredOptions, WithResourceReader(reader))
	require.NoError(t, err)
	errCh := make(chan error, 1)
	go func() {
		_, err := ev.EvaluateExpressionRaw(context.Background(), TextSource(`result = read("blocked:x").text`), "result")
		errCh <- err
	}()
	select {
	case <-started:
	case err := <-errCh:
		t.Fatalf("evaluation finished before reading the resource: %v", err)
	}
	return ev, started, release, errCh
}

func waitForEvaluationError(t *testing.T, result <-chan error) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(30 * time.Second):
		t.Fatal("timed out waiting for the evaluation to return")
		return nil
	}
}

func TestEvaluatorManager_CloseDuringEvaluation(t *testing.T) {
	manager := NewEvaluatorManager()
	ev, _, release, result := startBlockedEvaluation(t, manager)

	assert.NoError(t, manager.Close())
	assert.Error(t, waitForEvaluationError(t, result))
	assert.True(t, ev.Closed())

	// The reader finishes after the manager is closed. Handling its response must not panic.
	release()
	ev.(*evaluator).handleReadResource(&msgapi.ReadResource{EvaluatorId: ev.(*evaluator).evaluatorId, Uri: "blocked:x"})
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

func TestEvaluatorManager_CloseAfterNewEvaluatorWithCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for range 5 {
		manager := NewEvaluatorManager()
		ev, err := manager.NewEvaluator(ctx, PreconfiguredOptions)
		assert.Nil(t, ev)
		assert.ErrorIs(t, err, context.Canceled)
		assert.NoError(t, manager.Close())
		// Closing a second time is a no-op.
		assert.NoError(t, manager.Close())
		assert.Error(t, manager.(*evaluatorManager).send(&msgapi.CloseEvaluator{}))
	}
}
