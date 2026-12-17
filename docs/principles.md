# Principles

- [The Ethos](#the-ethos)
- [How to Use This Page](#how-to-use-this-page)
- [The Principles](#the-principles)
    - [1. Say It One Time](#1-say-it-one-time)
    - [2. Safe by Default, Open by Name](#2-safe-by-default-open-by-name)
    - [3. Fail at the Start](#3-fail-at-the-start)
    - [4. One Door for People and Programs](#4-one-door-for-people-and-programs)
    - [5. The Server Decides](#5-the-server-decides)
    - [6. HTML First, for Everyone](#6-html-first-for-everyone)
    - [7. Store Facts, Calculate the Rest](#7-store-facts-calculate-the-rest)
    - [8. One File to Run](#8-one-file-to-run)
    - [9. Use What People Know](#9-use-what-people-know)
    - [10. Say What Is True](#10-say-what-is-true)
- [When Two Principles Disagree](#when-two-principles-disagree)
- [What We Do Not Add](#what-we-do-not-add)
- [Where Bothy Is Not There Yet](#where-bothy-is-not-there-yet)
- [Proposing a Function](#proposing-a-function)

## The Ethos

A bothy is a simple hut in the hills. The door is not locked, and anyone can use it. It has the things that you need and few others. It keeps the weather out, and you leave it in good order for the next person.

This framework has the same purpose. It is a small, safe place to build an app. People and programs both come in through the same door. The person who built it is not there to help you at night, so it must work without them.

## How to Use This Page

Each principle has a rule and a test. A new function must pass the tests. If it cannot, either change the function or leave it out.

## The Principles

### 1. Say It One Time

A developer declares something in one place. Bothy makes the form, the checks, the API, the AI tool and the database column from it.

**Test:** If a rule changes, how many places must the developer edit? The answer must be one.

### 2. Safe by Default, Open by Name

The short way to write something is the safe way. To leave the protection, the developer must write a name that a reviewer can find, such as `AllOwners`, `Unsafe` or `Public`.

**Test:** If a developer forgets this function, is the app less safe? If so, the default is wrong.

### 3. Fail at the Start

A mistake in a declaration stops the app when it starts. The message says what is wrong and what to write. A mistake must not wait until a user finds it.

**Test:** Make a spelling mistake in the new function. Does the app start?

### 4. One Door for People and Programs

A form, a script and an AI agent use the same policy, the same checks and the same code. No caller gets a shorter way.

A program can prepare a dangerous step. A person decides if it occurs, and must see what will change in plain words.

**Test:** Can one type of caller do something that the policy refuses to a different type?

### 5. The Server Decides

The browser shows things and asks for things. The server checks each value and calculates each result. A value from a browser is a request, not a fact.

**Test:** Change the value in the tools of the browser. Does the app accept it?

### 6. HTML First, for Everyone

A page works as plain HTML. JavaScript makes it faster and more comfortable. A part that does not work with a keyboard, a screen reader or a small screen is not complete.

**Test:** Turn off JavaScript and do the task with the keyboard only.

### 7. Store Facts, Calculate the Rest

The database keeps what occurred. A total or a status that comes from other rows is a query. Pages read the data again when it changes, so nobody must remember to clear a cache.

**Test:** Can two places in the database disagree about the same thing?

### 8. One File to Run

An app is one program and one data folder. It does not need a different server, a build of JavaScript or a package from a stranger. Each new dependency is code that we must trust.

**Test:** Can a person deploy the app with a copy and one command?

### 9. Use What People Know

Go is Go, SQL is SQL and HTML is HTML. We do not make a new language. We add a new word only if it removes more work than it costs to learn.

**Test:** Can a developer who knows Go and SQL read the code, and say what it does?

### 10. Say What Is True

The documentation tells the limits first, and the samples compile. An error message helps the user to continue. We do not say that a thing is secure, fast or new without a reason that the reader can check.

**Test:** Would a user who reads only the documentation be surprised by the app?

## When Two Principles Disagree

Decide in this order:

1. The data of the user is safe.
2. The result is correct.
3. Everyone can use it.
4. The code is simple.
5. It is fast.

Thus a clear function that is slower wins against a fast one that is easy to use incorrectly.

## What We Do Not Add

- **A setting for each opinion.** A setting moves our decision to each developer. We decide, and we say why.
- **A function for one app.** It belongs in that app until a second app needs it.
- **A copy of the rules in JavaScript.** The two copies become different.
- **A way to turn off a protection for the full app.** Each exception is in the code, at the place that needs it.

## Where Bothy Is Not There Yet

We keep this list honest. A fix for an item here has priority over a new function.

| Principle | Gap |
|---|---|
| 2 | A call with `nil` inside a request has no owner check |
| 2 | Bothy finds `:me` in the SQL, but not if it is in the wrong place |
| 2 | An API token can do all that its user can do, and it has no end date |
| 4 | An approval shows a sentence from the developer, not the real changes |
| 6 | A calculation in a form needs a connection while the user types |
| 8 | The build needs a C compiler, because it compiles SQLite |
| 10 | Nobody independent has examined the security |

## Proposing a Function

Answer these questions in the pull request:

1. Which real app needs it, and what does the code look like there without it?
2. Which principle does it help, and which one does it cost?
3. What occurs if a developer forgets it, or writes it incorrectly?
4. What can we remove now that it exists?
