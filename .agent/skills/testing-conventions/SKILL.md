---
name: testing-conventions
description: >
  Follow the project's conventions for readable, explicit, maintainable Go tests
  across service, handler, repository, middleware, integration, and utility layers.
  Use when writing, reviewing, or refactoring tests.
license: MIT
disable-model-invocation: true
---

## Testing conventions

### Tests as executable documentation

- Tests are executable documentation of application behavior. A reader
  should be able to understand what an operation accepts, rejects,
  returns, and changes by reading its test scenarios without inspecting
  the production implementation.
- Optimize tests for readability, explicitness, and maintainability.
  Minimize the mental effort required to understand each scenario.
- Use `internal/module/catalogue/category/service_test.go` as the
  canonical reference for test structure, naming, mock configuration,
  execution, and assertions.
- Follow the established structure consistently across packages and
  testing layers. Adapt it to the responsibilities of each layer without
  introducing unnecessary abstractions.

### Test structure

- Use `TestService_Method`, `TestHandler_Method`, and
  `TestRepository_Method` naming conventions where applicable.
- Declare shared test data, model values, identifiers, and dependency
  errors at the beginning of the test function, before the scenario table.
- Declare the scenario table separately using `tests := []struct`.
  Do not declare anonymous tables directly inside range loops.
- Use `for _, tc := range tests` and `t.Run(tc.name, ...)`.
- Use descriptive, behavior-oriented scenario names that communicate
  the operation, relevant conditions, and expected outcome.
- Organize table fields in this order:
  1. Scenario name (`name`).
  2. Scenario-specific inputs.
  3. Dependency expectations (`setupMock`), where applicable.
  4. Expected results (`wantCategory`, `wantProducts`, `wantStatus`,
     `wantCode`, etc.).
  5. Expected error (`wantErr`), where applicable.
- Prefer meaningful domain-specific field names over generic argument
  containers or unnecessarily nested structures.
- Separate test execution into explicit sections:
  - `// Given`: prepare inputs, dependencies, mock expectations, and
    construct the subject under test.
  - `// When`: execute the operation being tested.
  - `// Then`: verify observable results, errors, and side effects.
- Use table-driven tests for scenarios sharing the same execution and
  assertion structure. Keep genuinely distinct workflows as focused
  standalone tests or subtests rather than forcing them into complicated
  tables.

### Mock configuration

- Test real concrete implementations through their constructors.
  Mock dependencies, never the subject under test.
- Create a fresh GoMock controller and fresh mock dependencies inside
  each subtest.
- Use scenario-specific `setupMock` functions to declare dependency
  expectations explicitly. Pass relevant mock dependencies directly.
- Keep dependency calls, arguments, return values, and errors visible
  within the scenario that requires them.
- Omit `setupMock` when no dependency calls are expected. Unexpected
  calls must still fail the test.
- Avoid boolean flags such as `callRepo`, `callAudit`, or `callService`
  that indirectly determine mock expectations through conditional
  execution logic.
- Keep expectations strict. Do not use `AnyTimes()`, permissive matchers,
  or relaxed call counts merely to simplify test setup.
- Verify call ordering when ordering is part of the behavioral contract.
- Keep transaction expectations explicit. Small helpers may remove
  repetitive transaction callback mechanics but must not conceal whether
  a transaction is expected.
- Do not reproduce production business logic in the test execution loop
  to determine which dependency calls should occur.

### Assertions

- Use Testify `require` for prerequisites and assertions whose failure
  makes subsequent assertions unsafe or meaningless.
- Prefer `require.ErrorIs(t, err, tc.wantErr)` when testing expected
  errors, including `nil`, where error identity is the contract.
- Use Testify `assert` for independent result comparisons.
- Prefer direct comparisons against explicit expected values.
- Avoid unnecessary conditional assertion branches and early returns
  when success and failure scenarios share the same assertion structure.
- Verify returned zero values, nil results, empty collections, and
  partial results according to the actual contract.
- Preserve the distinction between nil and empty collections when
  behaviorally significant.
- Never weaken assertions, mock expectations, or side-effect verification
  to simplify a test or make it pass.

### Layer-specific responsibilities

- Service tests: business rules, validation, dependency interactions,
  error propagation, transaction orchestration, audit logging, and
  absence of unintended side effects.
- Handler tests: request decoding, validation, authentication and
  organization context, service interactions, HTTP status mapping,
  and response serialization.
- Repository tests: real database behavior, persistence, constraints,
  organization isolation, filtering, ordering, and transactional behavior.
  Use existing database fixtures and integration testing infrastructure.
- Middleware tests: request context, authentication, authorization,
  dependency interactions, and whether downstream handlers are invoked.
- Integration tests: observable end-to-end behavior using real application
  wiring, HTTP requests, databases, and existing test utilities.
- Utility tests: focused input-output behavior and relevant boundaries
  without unnecessary infrastructure or mocks.
- Do not mechanically duplicate scenarios across layers. Test each
  behavior at the layer responsible for it.

### Test readability

- Keep each scenario understandable independently of other scenarios.
- Prefer explicit repetition over abstractions that conceal behavior.
- Extract helpers only for genuinely shared mechanical setup or
  non-trivial responsibilities.
- Avoid generic test runners, mock containers, fixture builders, and
  callback-heavy test structures unless they solve a demonstrated
  readability or maintenance problem.
- Do not share mutable state between scenarios.
- Keep tests deterministic, isolated, and independent of execution order.
- When refactoring tests, preserve existing scenarios, behavioral
  coverage, assertions, dependency expectations, and resource cleanup.
