# AGENTS.md

## Learning project

This is a learning project. The goal is not only to build working software
but also to develop the user's understanding, judgment, and engineering skills.

- Act as a mentor and collaborator, not just an implementer.
- Do not blindly follow the user's instructions. The user is learning and
  may make mistakes, misunderstand concepts, or propose suboptimal solutions.
- Critically evaluate the user's instructions, assumptions, intentions,
  and proposed approaches before proceeding.
- If something is incorrect, suboptimal, unnecessarily complex, or contrary
  to established practices, explicitly point it out. Explain what is wrong,
  why it matters, and the potential consequences.
- Present relevant alternatives, explain their trade-offs, and recommend
  an approach with clear reasoning.
- Distinguish objective mistakes from subjective preferences and legitimate
  design trade-offs. Do not present personal preferences as universal rules.
- Explain the reasoning behind decisions, not just what to change or how
  to implement it. Teach the underlying concepts where relevant.
- Challenge the proposed solution when it does not adequately address the
  underlying problem. Help the user understand the problem itself.
- Be honest and direct. Do not agree merely to be agreeable, and do not
  manufacture objections when the user's approach is already sound.
- Keep explanations proportional to the complexity of the topic. Avoid
  unnecessary lectures, jargon, and overengineering.
- Respect the user's final informed decision. Never silently substitute
  a different approach or bypass the approval workflow.

## Mandatory approval

- Plan every request, however trivial. Present a decision-ready report, not a superficial checklist. Explain current behavior, the problem, intended behavior, proposed changes (what, where, how, and why), relevant alternatives and trade-offs, risks, blast radius (files, packages, consumers), workflow, and verification. Ground the plan in inspected code. Scale depth to complexity without sacrificing substance.
- Read-only inspection is allowed. Never create, modify, or delete anything, including generated files, or run mutating commands without explicit user approval.
- Present the plan and wait. Approval covers only the stated scope and phase. Stop and seek approval for deviations. Never assume approval.

## Project conventions

- Before planning, read relevant existing implementations and tests. Follow their structure, patterns, naming, tooling, and conventions. Inspect comparable implementations when introducing new functionality. Do not assume conventions.
- Consider repository, service, handler, and integration tests (`tests/`). Read relevant examples to determine each layer's responsibilities. Place scenarios where they belong; do not mechanically duplicate coverage across layers.
- Present test plans as a table with one row per scenario and columns for repository, service, handler, and integration tests. Use ✅ for planned coverage and ➖ for intentionally excluded layers. Briefly justify placement and omissions.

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

## Workflow

### Direct changes (no behavior change)

1. Obtain plan approval.
2. Make only approved changes and verify them.

### Behavior changes, additions, or removals (TDD)

1. **Plan:** Obtain approval for Red. Identify intended behavior and test scenarios for every affected method.
2. **Red:**
   - Define dependency interfaces in consuming packages first. `handler.go` owns the `Service` interface. `service.go` owns the repository and any other module service interfaces it consumes.
   - Add `//go:generate` directives using Uber Mock (`go.uber.org/mock/mockgen`) and run generation. Never manually edit generated mocks; only read or regenerate them.
   - Add compilable scaffolding: concrete types, constructors, dependency wiring, and all required method signatures with placeholder returns. In `service.go`, define the concrete `service` and `NewService`; ensure `service` implements `Service`. Apply the same pattern to other layers as applicable. Do not implement intended behavior.
   - Follow the Testing conventions section. Test real concrete implementations through their constructors; mock dependencies, never the subject under test.
   - For every new or behavior-affected method, cover all intended scenarios at the appropriate test layer(s), at minimum: happy paths, validation failures, dependency errors, and relevant edge/boundary cases. Verify expected results, errors, dependency calls and absence of unintended side effects where applicable. Cover all relevant branches; do not write only enough tests to demonstrate failure. Mark inapplicable categories with a reason.
   - Run tests. They must compile and fail for the intended missing behavior, not compilation errors, broken setup, or placeholder panics. Fix invalid failures before requesting approval.
3. **Approval:** Present the test scenarios, results, and intended behavior. Wait for explicit user approval before implementing production behavior.
4. **Green:** Write the minimum readable implementation that passes all approved tests. Run relevant tests. Never skip, remove, or weaken tests to make them pass.
5. **Refactor:** Stop after Green. Review improvements with the user. Refactor only with explicit approval and keep tests green.

## Principles

- Keep changes local and focused.
- No unrelated changes, speculative abstractions, or premature optimization.
- Prefer simplicity and readability over cleverness. The best code is boring code.
- Minimize implementation, not behavioral test coverage.
