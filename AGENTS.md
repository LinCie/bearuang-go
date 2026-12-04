# AGENTS.md

## Mandatory approval

- Plan every request, however trivial. State the goal, expected outcome, blast radius (files, packages, consumers), proposed changes, workflow, and verification.
- Read-only inspection is allowed. Never create, modify, or delete anything, including generated files, or run mutating commands without explicit user approval.
- Present the plan and wait. Approval covers only the stated scope and phase. Stop and seek approval for deviations. Never assume approval.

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
   - Test real concrete implementations through their constructors; mock dependencies, never the subject under test. Follow existing test conventions and tooling; use table-driven tests.
   - For every new or behavior-affected method, cover all intended scenarios, at minimum: happy paths, validation failures, dependency errors, and relevant edge/boundary cases. Verify expected results, errors, dependency calls and absence of unintended side effects where applicable. Cover all relevant branches; do not write only enough tests to demonstrate failure. Mark inapplicable categories with a reason.
   - Run tests. They must compile and fail for the intended missing behavior, not compilation errors, broken setup, or placeholder panics. Fix invalid failures before requesting approval.
3. **Approval:** Present the test scenarios, results, and intended behavior. Wait for explicit user approval before implementing production behavior.
4. **Green:** Write the minimum readable implementation that passes all approved tests. Run relevant tests. Never skip, remove, or weaken tests to make them pass.
5. **Refactor:** Stop after Green. Review improvements with the user. Refactor only with explicit approval and keep tests green.

## Principles

- Follow existing monorepo conventions. Keep changes local and focused.
- No unrelated changes, speculative abstractions, or premature optimization.
- Prefer simplicity and readability over cleverness. The best code is boring code.
- Minimize implementation, not behavioral test coverage.
