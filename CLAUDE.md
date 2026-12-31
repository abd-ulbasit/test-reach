# Working in this repository

`reach` records what each end-to-end test makes real servers run and read, then says which tests a change can reach.
Read [docs/DESIGN.md](docs/DESIGN.md) first. If code and design disagree, the design changes first, with the reason.

## Order of importance

1. Never skip a test that could fail. Anything unknown means the test runs.
2. Say honestly what was measured. Misses are reported with an upper limit, never as "zero risk".
3. Skip more tests.

## Code

- Plain Go, standard library first. Each new dependency needs its reason in the commit message.
- One job per package. A function fits on a screen. A file over about 300 lines needs splitting.
- No reflection, no code generation, no generics or interfaces with one user.
- Every package opens with a comment: what it does, why it exists, what would go wrong if it were wrong.
- Comments explain why. Names explain what.
- Errors say what was being done and with which input. No silent fallbacks: a value we could not work out is an error, or an explicit unknown that never equals another unknown.
- Nothing may depend on map order.

## Tests

- Test first: see it fail, then make it pass.
- A check counts only after it has caught a mistake planted on purpose.
- Code that decides a verdict also gets mutation tests: change one line, a test must fail.
- Code that reads files or objects gets a fuzz test. Code that depends on the order of events gets many random orders and a printed seed.
- A test that sometimes fails is a bug. Find the cause, never retry until green.
- `make check` runs everything a change needs. `make bench` runs the safety test.

## Keep the judge apart

The benchmark (`bench/`) and the stop rules in the design judge the rule. Do not change them in the same commit as the rule. Making one weaker needs the owner's yes.

## Words

- Short sentences, everyday words, no em dashes.
- Every number comes from a file in this repository. Save the raw output.
- No names, addresses, tokens or home paths in files.
- Never write "first" or "only" about this project. Write "not found in my search" with a date.
