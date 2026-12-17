# How to Test

This guide outlines the testing strategy for `yutu`. We combine high-level strategic goals, repository-wide Go testing conventions (`pkg/`, `cmd/`, `internal/`), and specific patterns for YouTube resource packages under `pkg/<resource>`.

## 0. High-Level Strategy

### 0.1. Philosophy
Our testing philosophy focuses on **confidence** and **maintainability**. Tests should give us confidence that the code works as expected and allow us to refactor safely. We prefer comprehensive unit tests that mock external dependencies (YouTube API) over flaky end-to-end tests.

### 0.2. Test-Driven Development (TDD)
We encourage a TDD approach, especially when adding new resources:
1. **Define the Interface**: Write the `TestNew<Resource>` test first. This forces you to design the API surface (Options pattern) before implementation.
2. **Define Behavior**: Write the test for a specific method (e.g., `Get` or `Insert`) using the shared `common.NewTestService` helper to mock the expected YouTube API interaction.
3. **Implement**: Write the code to make the tests pass.
4. **Refactor**: Clean up the code while keeping tests green.

### 0.3. Coverage Targets
- **Target**: We aim for **>80%** code coverage for domain logic in `pkg/`.
- **Critical Paths**: Authentication, flag parsing, and API request construction must have near 100% coverage.
- **Tools**: Use `go test -cover`, `go test -coverprofile`, `go tool cover -func`, or the Bazel coverage report to identify gaps.

### 0.4. Continuous Integration
Tests are run automatically on every Pull Request via GitHub Actions.
- **Fast Feedback**: Unit tests (`go test ./...`) should be fast.
- **Hermeticity**: Tests must not depend on external internet access or host credentials/files. Use the shared `pkg/common` HTTP test helpers for YouTube API calls, and local `httptest` servers for non-YouTube HTTP endpoints such as OAuth token exchanges.

---

## 1. General Testing Guidelines (All Packages)

These conventions apply across the entire codebase (`pkg/`, `cmd/`, and `internal/`).

### 1.1. Location & Naming
- **Co-location**: Place `*_test.go` files next to the code they test (e.g., `pkg/<resource>/<resource>_test.go`, `cmd/<resource>/<subcommand>_test.go`, `internal/tools/<tool>/*_test.go`).
- **Naming**:
  - Functions: `Test<Func>` (e.g., `TestPrintJSON`, `TestOpenFile`).
  - Constructors: `TestNew<Type>` (e.g., `TestNewChannel`, `TestNewY2BService`).
  - Methods: `Test<Type>_<Method>` (e.g., `TestChannel_Get`, `TestUpdateOpts_Build`, `TestSvc_GetTokenFromWeb`).
  - Focused regression or specialized tests: `Test<Type>_<Method>_<Behavior>` (e.g., `TestInsert_DoesNotOfferTrackFields`, `TestInstance_Close_Nil`).

### 1.2. Table-Driven Tests & Subtests
Prefer table-driven tests with `t.Run` whenever testing multiple inputs, modes, or error paths for the same function or method:
- Group related happy-path and error cases into one `Test<Func>` or `Test<Type>_<Method>` instead of splitting them into many standalone `TestFoo_CaseA`, `TestFoo_CaseB`, `TestFoo_Error` functions.
- Always include a descriptive `name` field and wrap each case in `t.Run(tt.name, func(t *testing.T) { ... })` so individual cases can be filtered with `-run`.
- When scenarios need distinct setup (for example, different concurrency or server lifecycles), group them as named `t.Run(...)` subtests under one parent test function.

```go
func TestParseGoWorkVersion(t *testing.T) {
    tests := []struct {
        name    string
        content string
        want    string
        wantErr bool
    }{
        {
            name:    "valid go.work",
            content: "go 1.27.4\n\nuse .\n",
            want:    "1.27.4",
        },
        {
            name:    "missing go directive",
            content: "use .\n",
            wantErr: true,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            got, err := parseGoWorkVersion(tt.content)
            if (err != nil) != tt.wantErr {
                t.Fatalf("parseGoWorkVersion() error = %v, wantErr %v", err, tt.wantErr)
            }
            if got != tt.want {
                t.Errorf("parseGoWorkVersion() = %q, want %q", got, tt.want)
            }
        })
    }
}
```

### 1.3. Isolation, Cleanup & Hermeticity
- **Context**: Use `t.Context()` instead of `context.Background()` or `context.TODO()`.
- **Temp files & working dir**: Use `t.TempDir()` and `t.Chdir(...)`. Avoid creating temporary test files directly in the repository directory; when code reads through `pkg.Root`, use `common.UseTempRoot(t)` (or open `t.TempDir()` with `os.OpenRoot` and restore `pkg.Root` in `t.Cleanup` in packages that cannot import `pkg/common`).
- **Environment variables**: Use `t.Setenv(key, val)`. When a test needs a variable to be completely unset for `os.LookupEnv`, register restoration first with `t.Setenv(key, "")` and then call `_ = os.Unsetenv(key)`.
- **Global state & resources**: Use `t.Cleanup(...)` rather than `defer` when restoring package-level globals (such as `pkg.Root`, `pkg.RootDir`, `utils.IsInteractive`, `common.DefaultServiceProvider`, or Cobra flags) and closing shared handles.
- **Helpers**: Extract repeated setup boilerplate into small local helpers marked with `t.Helper()`.

### 1.4. Modern Go Idioms in Tests
- **Pointer literals**: Use `new(value)` (e.g., `WithMine(new(true))`, `WithDescription(new("text"))`) instead of temporary variables or inline closures.
- **Assertions**: Prefer `errors.Is` / `errors.AsType` for error checks and `slices.Equal` for slice comparisons.
- **Local HTTP servers**: Use `common.NewTestService(t, handler)` for YouTube API tests. For non-YouTube HTTP endpoints (such as OAuth token exchanges or token verifiers in `pkg/auth`), prefer `httptest.NewTestServer(t, handler)` (with `ts.Start()`) so server cleanup is tied to `t`.

### 1.5. Testing CLI Commands (`cmd/`) and Internal Tools (`internal/`)
- **CLI flag & option wiring (`cmd/`)**: Bind flags onto a fresh `&cobra.Command{}`, call `ParseFlags(...)`, and verify the struct returned by `opts.build(c.Flags())`. Specifically verify that omitted optional flags remain `nil` (via `utils.OptIfChanged`) so partial updates do not clobber existing values.
- **Internal tools (`internal/`)**: Run against `t.TempDir()` (or an isolated temporary git repository) with in-memory `stdin`/`stdout`/`stderr` buffers rather than touching the real workspace.

---

## 2. Testing Resource Constructors (`New<Resource>`)

Resource packages under `pkg/<resource>` use the Functional Options pattern. Constructor tests should verify option wiring and resource-specific branching without repeating generic `pkg/common` coverage or no-op cases.

**Recommended Test Cases:**
- `with all options`: Verify every field is set correctly.
- `with no options`: Verify defaults.
- `nil boolean option(s) do not overwrite`: When a resource has `*bool` options with `if x != nil` guards, pass `new(false)` followed by `nil` to confirm `nil` leaves the value intact (and `false` is preserved).
- Resource-specific option guards or transformations, only when the option itself contains branching logic.

Do **not** repeat `WithMaxResults(0)` / `WithMaxResults(-1)` boundary tests (covered once by `pkg/common.TestWithMaxResults`), empty-string no-op cases, or redundant partial-option subsets.

**Example Structure:**
```go
func TestNewChannel(t *testing.T) {
    tests := []struct {
        name string
        opts []Option
        want *Channel
    }{
        {
            name: "with all options",
            opts: []Option{WithTitle("Test"), WithMine(new(true)), ...},
            want: &Channel{Title: "Test", Mine: new(true), ...},
        },
        {
            name: "with no options",
            want: &Channel{},
        },
        {
            name: "nil boolean options do not overwrite",
            opts: []Option{WithMine(new(false)), WithMine(nil)},
            want: &Channel{Mine: new(false)},
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            if got := NewChannel(tt.opts...); !reflect.DeepEqual(got, tt.want) {
                t.Errorf("NewChannel() = %v, want %v", got, tt.want)
            }
        })
    }
}
```

## 3. Testing Resource Methods (`Get`, `List`, `Insert`, `Update`, `Delete`)

We **do not** use a mocking library for the YouTube service. Instead, resource package tests should use `common.NewTestService`, which wraps `httptest.NewTestServer` and returns a real `*youtube.Service` pointed at the local test server. This allows us to verify exact HTTP requests (method, query params, body) while keeping tests hermetic.

### 3.1. Mocking the API

Create a handler that acts as the YouTube API, then pass it to `common.NewTestService`.

```go
svc := common.NewTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
    // 1. Verify Request
    if r.Method != "GET" {
        t.Errorf("expected GET, got %s", r.Method)
    }
    if r.URL.Query().Get("part") != "snippet" {
        t.Errorf("expected part=snippet")
    }

    // 2. Mock Response
    w.Header().Set("Content-Type", "application/json")
    _, _ = w.Write([]byte(`{ "items": [ { "id": "1", "snippet": { "title": "Test" } } ] }`))
}))
```

### 3.2. Injecting the Mock Service

Inject the mock service through the resource's `WithService` option.

```go
resource := NewVideo(
    WithService(svc),
    WithIds([]string{"video-id"}),
    WithMaxResults(1),
)

got, err := resource.Get()
```

Prefer `common.NewTestService` over directly calling `httptest.NewServer` or `httptest.NewTestServer` for YouTube API tests.

### 3.3. Pagination

Generic pagination behavior (`pageToken` chaining, `MaxResults` capping, partial results on error) is tested once in `pkg/common/common_test.go` (`TestPaginate`). Resource `Get` tests that delegate to `common.Paginate` do not need to duplicate multi-page pagination tests — focus them on verifying resource-specific query parameters, filters, and API error handling.

Only write an explicit `pageToken` handler in a resource package when that resource implements custom pagination logic (or when testing resource-specific partial-result handling).

```go
func(w http.ResponseWriter, r *http.Request) {
    token := r.URL.Query().Get("pageToken")
    if token == "" {
        // Return page 1 and nextPageToken
    } else if token == "page-2" {
        // Return page 2
    }
}
```

### 3.4. Partial Results and Output Errors

For paginated list methods, `common.Paginate` may return both partial items and an error when a later page fails. `List` methods should still print the partial items and return all errors:

```go
items, err := r.Get()
if err != nil && items == nil {
    return err
}

return errors.Join(
    err,
    common.PrintList(...),
)
```

Add focused regression coverage when changing this behavior, especially for cases where both the fetch and writer fail.

### 3.5. Batch Operations

For methods that operate on multiple IDs, do not stop after the first per-item failure unless later items depend on that failure. Accumulate errors and continue:

```go
func (r *Resource) Delete(writer io.Writer) (errs error) {
    if errs = r.EnsureService(); errs != nil {
        return errs
    }

    for _, id := range r.Ids {
        err := call.Do()
        if err != nil {
            errs = errors.Join(errs, errDeleteResource, err)
            continue
        }

        _, err = fmt.Fprintf(writer, "Resource %s deleted\n", id)
        errs = errors.Join(errs, err)
    }

    return errs
}
```

Keep checks around operation errors when they control flow. For example, if an API call fails, do not print a success message for that item.

## 4. Testing Output Formats

For `List` methods, use `common.RunListTest` to verify the standard JSON/YAML/table output matrix:

```go
func TestVideo_List(t *testing.T) {
    common.RunListTest(
        t,
        `{"items":[{"id":"video-id","snippet":{"title":"Title"}}]}`,
        func(svc *youtube.Service, output string) func(io.Writer) error {
            v := NewVideo(WithService(svc), WithOutput(output), WithMaxResults(1))
            return v.List
        },
    )
}
```

For mutation methods (`Insert`, `Update`, etc.) that delegate formatting to `common.PrintResult`, do not repeat `json`/`yaml`/`silent` output loops in every resource test — those branches are covered in `pkg/common/common_test.go`. Test the resource's default output path and its request/error behavior instead.

When testing writer failures, use `common.ErrWriter{}` (or `common.ErrWriter{Err: wantErr}`) and assert the returned error:

```go
err := resource.List(common.ErrWriter{Err: wantErr})
if !errors.Is(err, wantErr) {
    t.Errorf("List() error = %v, want %v", err, wantErr)
}
```

## 5. Testing Timeouts and Cancellation

For timeout or cancellation code, prefer `testing/synctest` when possible. It keeps tests fast and deterministic without real sleeps.

```go
func TestSvc_WaitForCode(t *testing.T) {
    t.Run("timeout", func(t *testing.T) {
        synctest.Test(t, func(t *testing.T) {
            s := NewY2BService(WithCallbackTimeout(2 * time.Minute)).(*svc)

            _, err := s.waitForCode(make(chan string))
            if err == nil || !strings.Contains(err.Error(), "authorization timed out after 2m0s") {
                t.Fatalf("waitForCode() error = %v", err)
            }
        })
    })
}
```

Use normal contexts for immediate cancellation cases:

```go
ctx, cancel := context.WithCancel(t.Context())
cancel()

s := NewY2BService(WithContext(ctx)).(*svc)
_, err := s.waitForCode(make(chan string))
```

## 6. Running Tests

You can run tests using standard Go tools, Bazel, or the CLI smoke test script.

**Standard Go:**
```bash
go test ./...
# Single package / verbose single test
go test -v ./pkg/channel -run TestChannel_Get
```

**Bazel:**
```bash
bazel test //...
```

**CLI Smoke Tests:**
```bash
./scripts/command-test.sh
```
