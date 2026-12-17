# Contribution Guide

- [Bug Reports](#bug-reports)
- [Development](#development)
- [New Functions](#new-functions)
- [Code Style](#code-style)
- [Documentation](#documentation)

## Bug Reports

Open an issue on GitHub. Include the Go version, the smallest code that shows the problem, and the result that you expected.

> [!WARNING]
> Do not report a security problem in a public issue. Use a private security report on GitHub if the repository offers one. If it does not, open an issue that asks for a private contact, and leave out the details.

## Development

```sh
git clone https://github.com/gwhitdev/Bothy
cd Bothy
go test -race ./...
```

GitHub runs the same tests for each pull request. It also builds the [sample deployment](deployment.md) and starts it.

## New Functions

Read the [principles](principles.md) first. Each new function must pass their tests. Answer the [four questions](principles.md#proposing-a-function) in the pull request.

## Code Style

- Run `gofmt` and `go vet` before you commit.
- Use the Go standard library. A new package needs a strong reason.
- Add a test that fails without your change.
- A wrong declaration must stop the app at the start, with a message that tells the developer what to correct.

## Documentation

The documentation is in the `docs` folder. Each Go sample must compile. A test checks this:

```sh
go test ./docs
```

To read the documentation as a website, run `go run ./docs`.
