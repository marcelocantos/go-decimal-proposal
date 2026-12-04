# Proposal: Add decimal floating-point types

Original proposal: Mura Li ([@typeless](https://github.com/typeless))

Design document: Marcelo Cantos (marcelo.cantos@gmail.com) and
Michael Howard ([MiguelDecimal128](https://github.com/migueldecimal128))

Last updated: 2026-12-04

Discussion at [#19787](https://go.dev/issue/19787)

**The design document for submission to
[golang/proposal](https://go.googlesource.com/proposal) is
[`design/19787-decimal.md`](design/19787-decimal.md).** This README is the
longer working record behind it: the history of each decision, the
verification and the research.

Related issues: [#82668](https://go.dev/issue/82668), [#12127](https://go.dev/issue/12127), [#19770](https://go.dev/issue/19770), [#26699](https://go.dev/issue/26699), [#9455](https://go.dev/issue/9455)

## Abstract

We propose adding two new built-in numeric types to Go:
`decimal64` and `decimal128`,
following IEEE 754-2019 decimal floating-point arithmetic,
in software on most targets
and in hardware on the IBM targets Go already supports
([design decision 10](#design-decisions)).

These types use the same operator syntax as `float32` and `float64`:
they support arithmetic operators (`+`, `-`, `*`, `/`),
comparison operators (`==`, `!=`, `<`, `<=`, `>`, `>=`),
and participate in Go's existing constant and type system.
No new syntax or operator is introduced.
The constant system does change:
real numeric constants gain an optional *quantum* attribute
(the exponent that distinguishes `1.50` from `1.5`),
used in decimal conversion and typed decimal constant arithmetic.
It is an attribute of existing constants rather than a new constant kind,
but every constant operation must propagate it.
Untyped constant values and their default types remain unchanged.

The primary motivation is financial and business software,
and anywhere else quantities are stipulated in decimal:
prices, rates, taxes, tariffs and regulated limits.
There, base-10 arithmetic is essential for correctness,
and a library decimal type, excluded from Go's operators,
constants and equality, is inadequate for the code that handles them.

Both this document and the accompanying implementation
were largely produced with the assistance of agentic AI,
with human direction.
The implementation is a fork of Go,
and it can be run in the [playground](https://marcelocantos.github.io/go-decimal-proposal/).
It exists to run the playground and to make questions about the design
concrete. It is not currently offered as the proposed implementation
and shouldn't be evaluated as one.
Its arithmetic is one kernel, `internal/bid`,
checked against an exact reference model,
a conformance suite written without reference to the kernel, and published test vectors.
GDB shows decimal values through a printer in Go's GDB support script;
Delve has no decimal support yet. Default formatting and wire formats
are implemented, with the exceptions described below, including
text that does not retain NaN payloads, as for floats.
An independent audit on 2026-10-27
([docs/audits/deep-dive-2026-10-27.md](docs/audits/deep-dive-2026-10-27.md))
found the first implementation's arithmetic kernel wrong on ordinary inputs,
and the design decisions recorded in
[Design decisions](#design-decisions) followed from it.
The kernel was then rewritten and reviewed
([docs/audits/kernel-review-2026-10-31.md](docs/audits/kernel-review-2026-10-31.md)).
[Implementation status](#implementation-status) summarises what is verified
and what is still wrong or missing.

**Try it now:** A [live playground](https://marcelocantos.github.io/go-decimal-proposal/)
compiles and runs `decimal64` and `decimal128` programs in your browser.

**Reading guide:**
This is a long document. Depending on your interest:

- **"Show me what it looks like"** — read [Examples](#examples).
- **"Why not just use a library?"** — read [Why a library is inadequate](#why-a-library-is-inadequate).
- **"What breaks?"** — read [Compatibility](#compatibility).
- **"How real is the implementation?"** — read [Implementation status](#implementation-status) and the [Roadmap](ROADMAP.md).
- **"What's the spec impact?"** — read [Language spec changes](#language-spec-changes).
- **"What has been decided, and why?"** — read [Design decisions](#design-decisions).
- **"What about money, fixed-point, big decimals?"** — read [Non-goals](#non-goals).

## Contents

- [Links](#links)
- [Language change questionnaire](#language-change-questionnaire)
- [Background](#background)
- [Proposal](#proposal)
- [Design decisions](#design-decisions)
- [Non-goals](#non-goals)
- [Examples](#examples)
- [Rationale](#rationale)
- [Compatibility](#compatibility)
- [Implementation](#implementation)
- [Open issues](#open-issues)
- [Authors](#authors)
- [Acknowledgements](#acknowledgements)

## Links

- **Proposal discussion**: https://go.dev/issue/19787
- **Implementation**: https://github.com/marcelocantos/go/tree/decimal
- **This document**: https://github.com/marcelocantos/go-decimal-proposal
- **IEEE 754-2019**: https://standards.ieee.org/ieee/754/6210/
- **Intel DFP library**: https://www.intel.com/content/www/us/en/developer/articles/tool/intel-decimal-floating-point-math-library.html
- **Cowlishaw decimal FAQ**: http://speleotrove.com/decimal/decifaq1.html
- **Roadmap**: [ROADMAP.md](ROADMAP.md) — post-acceptance work required for production readiness

## Language change questionnaire

Per the [Go 2 language change template](https://github.com/golang/proposal/blob/master/go2-language-changes.md):

- **Would you consider yourself a novice, intermediate, or experienced Go programmer?**
  Experienced. Over ten years of active use,
  including championing adoption of Go
  at a major financial institution.

- **What other languages do you have experience with?**
  C/C++, Java, Python, C#, F#, JS/TS, Basic (many flavors),
  OCaml, Perl, Objective-C/C++, Pascal,
  Assembly (Z-80, x86, ARM), Erlang, HTML.

- **Would this change make Go easier or harder to learn, and why?**
  Marginally harder: two new predeclared type names,
  and the quantum, which is what decimal users already know
  as trailing zeros (`1.50` is not written `1.5`).
  Developers who don't need decimal types can ignore them,
  just as most Go programmers never use `complex64` or `complex128`.
  Developers who do will find the types immediately familiar:
  they work like `float64`, with operators and constants.

- **Has this idea, or one like it, been proposed before?
  If so, how does this proposal differ?**
  Yes. [#19787](https://go.dev/issue/19787) (2017) proposed decimal types
  but had no implementation.
  [#12127](https://go.dev/issue/12127) proposed a `math/big.Decimal` library type.
  [#19770](https://go.dev/issue/19770) requested operator overloading
  specifically to enable decimal libraries.
  This proposal supplies a compiler prototype and playground,
  proposes rules for constants, quantum and formatting,
  and proposes built-in types rather than a library.

- **Who does this proposal help, and why?**
  Developers building financial, e-commerce, accounting,
  and database-backed software — see [Who needs this](#who-needs-this).
  `shopspring/decimal` alone has over 40,000 importing packages,
  and many more programs use integer-cents workarounds.

- **What is the proposed change?**
  Two new predeclared types (`decimal64`, `decimal128`)
  with the same operator set as `float64`.
  See [Proposal](#proposal) for the precise specification
  and [Language spec changes](#language-spec-changes) for verbatim spec text.

- **Is this change backward compatible?**
  Mostly, with two known exceptions (see [Compatibility](#compatibility)).
  Generic code that instantiates a function whose constraint lists today's
  ordered types, from a type parameter constrained by `cmp.Ordered`, stops
  compiling once `cmp.Ordered` includes the decimal types.
  And at run time, code that switches on `reflect.Kind` without a case for
  the new kinds can mishandle decimal values; mongo-driver panics at
  start-up once the types are on by default, whether or not a program
  uses them.
  The new `reflect.Kind` and `go/types.BasicKind` values
  are appended, so no existing value changes, and the types require
  `go1.28` in `go.mod` and `GOEXPERIMENT=decimal`;
  see [Compatibility](#compatibility).
  The new names are predeclared identifiers (not keywords)
  and can be shadowed, like `int` or `string`.

- **Show example code before and after the change.**

  Before (library):
  ```go
  total := price.Mul(qty).Mul(decimal.NewFromInt(1).Add(taxRate))
  ```
  After (built-in):
  ```go
  total := price * qty * (1 + taxRate)
  ```
  See [Examples](#examples) and [Why a library is inadequate](#why-a-library-is-inadequate)
  for more detailed comparisons.

- **What is the cost of this proposal?**
  - **Tools affected:** `go vet` (printf analyzer, done in the fork's
    vendored copy of `x/tools`, not yet sent upstream),
    `gopls` (type support — needs verification),
    `go/types` (done, including typed decimal constant folding).
    Third-party tools that exhaustively switch on `reflect.Kind`
    or `go/types.BasicKind` will need updates;
    see the [roadmap](ROADMAP.md) for details.
  - **Compile time cost:** Not measured. Constant propagation, folding
    and export data need measurement through the compiler.
    Export data carries each floating-point constant's quantum,
    a small integer alongside the exact value `go/constant` already holds.
  - **Run time cost:** No decimal arithmetic cost is intended for programs
    that do not use it; broad regressions have not been measured. Code size
    is affected:
    a program that imports `fmt` links 63,456 bytes of `internal/bid`
    (darwin/arm64, with the experiment on or off), 40,000 of them the
    table of four-digit strings that formatting uses.
    For programs that do, see [Performance](#performance):
    through the operators, two 34-digit `decimal128` values add in about
    7 ns and multiply in about 9, the kernel adds two `decimal64` values in
    about 5 ns and multiplies them in about 4, against about 1 ns for
    `float64` in the same benchmark loop, and `+`, `-`, `*` and the
    comparisons on word-sized operands take under 1.2 ns.
    No exported function of the kernel allocates (`TestAllocs`).
  - **Execution:** The arithmetic kernel has been rewritten and validated
    against an exact oracle and conformance vectors,
    and upstream `master` has been merged into the branch.
    The design decisions are implemented, apart from Delve support and
    the `s390x` hardware backend, so the branch can be split into
    reviewable CLs.
    See [Implementation status](#implementation-status)
    and the [roadmap](ROADMAP.md).

- **Can you describe a possible implementation?
  Do you have a prototype?**
  A compiler prototype exists; [Implementation](#implementation) identifies
  its pinned revision. It changes the arithmetic kernel, compiler, runtime,
  reflection, formatting, codecs, SQL conversion and generic constraints.

  The tests include an exact `math/big` oracle
  and 4,723 conformance vectors, most written without reference to the kernel.
  Parts of the design are not implemented yet.
  A [live playground](https://marcelocantos.github.io/go-decimal-proposal/)
  runs the fork in the browser.
  See [Implementation](#implementation) and
  [Implementation status](#implementation-status) for details.

- **Orthogonality: how does this change interact or overlap
  with existing features?**
  See [Interaction with other language features](#interaction-with-other-language-features).
  Decimal types participate in type switches, generic constraints,
  `reflect`, and `unsafe.Sizeof`
  with decimal-specific equality, hashing and representation rules.
  `go/constant` carries the quantum, both type checkers agree on typed
  decimal rounding, and export data carries the quantum across packages.

- **Is the goal of this change a performance improvement?**
  No. The goal is correctness for base-10 arithmetic.
  See [Performance](#performance) for benchmark data.

- **Does this affect error handling?**
  No. As with `float64`, an operator can't return an error,
  so division by zero and overflow produce infinity or NaN,
  and a calculation can be checked once at the end.
  Business rounding is explicit, through `Quantize`,
  which rounds to a quantum in a rounding direction every call names,
  and `QuoQuantize`, which divides and rounds once to a quantum.

- **Is this about generics?**
  No, though `decimal64` and `decimal128` are added
  to the `cmp.Ordered` constraint,
  which is a natural consequence of being ordered types,
  and which can break some existing generic code
  (see [Compatibility](#compatibility)).

## Background

### The problem

Binary floating-point types cannot exactly represent
many common decimal fractions.
The value `0.1` in `float64` is actually
`0.1000000000000000055511151231257827021181583404541015625`.
This leads to well-documented problems in financial software:

```go
a, b := 0.1, 0.2
fmt.Println(a + b) // 0.30000000000000004
```

This is not a bug in Go or in IEEE 754 binary floating-point.
It is a fundamental consequence of using a base-2 representation
for values that humans think about in base-10.
[Mike Cowlishaw's FAQ](http://speleotrove.com/decimal/decifaq1.html#inexact)
covers this in detail.

### Who needs this

Decimal arithmetic matters wherever a quantity is stipulated rather than
measured: someone wrote it in base 10 in a contract, a law, a tariff or a
standard, and the digits, the rounding and the trailing zeros are part of
what was agreed. Money is the largest case, and the percentages and rates
applied to it are the next. These communities need it routinely:

- **Banking and finance.**
  Calculations must match the results a human would get with pen and paper.
  Rounding a half-cent the wrong way causes reconciliation failures at scale.

- **E-commerce, billing and tax.**
  Prices, tax rates, discounts, metering and payment processing
  all operate in base 10.

- **Databases.**
  SQL `DECIMAL` and `NUMERIC` types are base 10.
  PostgreSQL, MySQL, Oracle, SQL Server, MongoDB (decimal128)
  and CockroachDB all use decimal representations.
  Go programs that work with them convert through strings
  or a library type.

- **Accounting and ERP systems.**
  `price * quantity * tax_rate` must produce the decimal result
  that Excel, COBOL and other business tools produce.

- **Regulated measurement.**
  Clinical results, pharmacopoeia limits and food labelling
  define their rounding rules on decimal digits,
  and `1.50` and `1.5` claim different precision.

- **Data interchange.**
  [Apache Arrow](https://arrow.apache.org/docs/format/Columnar.html#decimal) defines `Decimal128` and `Decimal256`.
  [BSON](https://bsonspec.org/spec.html) (MongoDB) has a `decimal128` type.
  The IETF ["Structured Field Values for HTTP" (RFC 9651)](https://www.rfc-editor.org/rfc/rfc9651)
  includes a decimal type.

The demand is not hypothetical.
[`shopspring/decimal`](https://github.com/shopspring/decimal)
alone had 40,713 importing packages on pkg.go.dev on 3 November 2026,
and `cockroachdb/apd`, `ericlagergren/decimal` and others add more.
[#19787](https://go.dev/issue/19787) has been open since 2017.
According to the
[2025 Go Developer Survey](https://go.dev/blog/survey2025),
13% of Go developers work in financial services.

These numbers understate the demand.
Many Go developers avoid decimal libraries entirely
and store money as `int64` cents,
a workaround that is pervasive in blog posts, forum answers and guides.
Libraries such as [`Rhymond/go-money`](https://github.com/Rhymond/go-money)
and [`robaho/fixed`](https://github.com/robaho/fixed)
exist to formalize that pattern,
and the Stripe Go SDK uses `int64` minor units for every amount.
These developers need decimal arithmetic
and have concluded that library decimals cost too much to use.
A built-in type with operators and constants
lets them write what they mean.

### Why a library is inadequate

A library can compute decimal arithmetic.
`shopspring/decimal` does today, and [#82668](https://go.dev/issue/82668)
proposes a careful `math/decimal` for the standard library.
The question is not whether Go can compute in base 10.
It is whether decimal numbers get to be numbers in Go,
with operators, constants and equality,
or remain values that programs call methods on.
Go reserves those for its predeclared types,
so every library pays the same price, however well it is designed.
This section argues that the price is too high,
and that it lands on exactly the code that can least afford it.

#### What a library can't do

- **Operators.**
  `price * qty * (1 - discount)` becomes
  `price.Mul(qty).Mul(One.Sub(discount))`.
  Precedence is gone from the page,
  and the reader must reconstruct the intended formula in their head.
- **Constants.**
  A library's constants are strings parsed at init
  (`decimal.MustParse("0.20")`),
  with no compile-time check and a run-time failure mode,
  and the literal `0.20` typed from habit is silently a `float64`.
  With a built-in type, `var vat decimal64 = 0.20` is checked when it is compiled,
  under the untyped-constant rules the spec already has.
- **Constant expressions.**
  Finance code is full of constants derived from other constants:
  `const gross = 1 + vat`, `const daily = annual / 360`,
  `const eurPerDem = 1 / 1.95583`.
  An untyped constant expression is evaluated exactly
  and rounded once, on conversion to a decimal type,
  so `daily` is correctly rounded at either width from one declaration.
  A library computes such values at run time
  and keeps them in package-level variables
  that are mutable and depend on initialization order.
- **Equality.**
  A struct compares field by field, so every library faces a dilemma.
  [`woodsbury/decimal128`](https://github.com/woodsbury/decimal128),
  a careful fixed-size IEEE 754 implementation,
  is `struct { lo, hi uint64 }`: `==` compiles,
  reports `1.5 != 1.50`,
  and reports a NaN equal to itself, because its fields are integers.
  [#82668](https://go.dev/issue/82668) takes the other choice
  and disables `==` with a `_ [0]func()` field,
  so its `Decimal` can't be a map key,
  can't be a field of a comparable struct,
  and can't be compared with `==` at all.
  Numeric equality across a cohort, where `1.5 == 1.50`
  and each keeps its own digits, is something only the language can define.
- **Ordering and generics.**
  `cmp.Ordered` is a fixed set of predeclared types,
  so no library decimal satisfies it.
  `slices.Sort`, `min`, `max`, `slices.Max`
  and every generic numeric function written against `cmp.Ordered`
  are closed to it.
- **IEEE 754 behaviour.**
  A library can define NaN and infinity as values,
  but not their behaviour under `==` and `<` or as map keys,
  so a library NaN either equals itself or can't be compared at all.
  [#82668](https://go.dev/issue/82668) leaves the special values out.
- **Decimal hardware.**
  IBM's POWER and Z processors do decimal arithmetic in silicon,
  and Go already runs on both.
  A built-in type lets the compiler make `a + b` one instruction
  with its operands in registers, as it does for `float64`.
  See [Native decimal hardware](#native-decimal-hardware).

These gaps belong to the language, not to any library.
#82668's disabled `==` and string constants are where Go leaves every
decimal library, however it is designed.

#### Where the shortfall lands

Decimal arithmetic exists because binary floating point
gives wrong answers for money.
The errors are silent, and are found by auditors and customers.
A library makes the correct path the verbose one
and leaves the incorrect path,
`price * qty * (1 - discount)` in `float64`,
as the natural one.
The result is visible in the ecosystem described in
[Who needs this](#who-needs-this):
tens of thousands of packages import a decimal library,
`float64` is still everywhere in Go billing code,
and many teams have given up on both
and store money as `int64` cents.

Cents can be perfectly correct, and they go wrong easily.
A forgotten multiply or divide by 100 compiles, runs
and returns a plausible number.
Nothing fails, so the error surfaces only when someone spots the wrong amount.
It's a recurring class of bug: code that assumed every currency
has two decimal places
[charged 300,000 yen for a 3,000-yen item](https://www.drupal.org/project/commerce_stripe/issues/2913605)
in testing.
`int64` also runs out of room sooner than it appears to.
A calculation that carries amounts to eight decimal places
and rates in parts per million overflows a balance-times-rate product
at a balance of about $1.8 million,
and Go's integer overflow wraps silently.

When the correct path is ugly, people route around it.
The job of a decimal type is to drive engineers into the pit of success
by making the correct path the default,
and only a built-in type can do that,
because only a built-in type gets operators,
compile-time constants and `==`.

#### The bar and the precedent

Go has a precedent:
`complex64` and `complex128` are a numeric kind with operators,
constants and conversions,
added for a user base that is small
next to the 13% of Go developers who work in financial services
([2025 Go Developer Survey](https://go.dev/blog/survey2025)).
This proposal asks for a comparable slot:
a row in the numeric table,
the existing untyped-constant rules,
no new operators and no new literal syntax.
If complex earned a place as a built-in kind,
decimal's claim is stronger:
it has far more users,
and the bugs it prevents are in their money.

Other languages have made the same call.
C# put `decimal` in the language in 2002,
and it is among its least controversial features.
C23 added `_Decimal64` and `_Decimal128` as built-in types
rather than as a library,
in a language with no shortage of libraries.
COBOL has had native decimal arithmetic since 1959,
and it is one reason COBOL still runs the systems
that Go is now asked to replace.

#### What adoption needs

A library rarely becomes the default; a built-in type does.
It will appear in the Tour,
in `database/sql` and in drivers' mappings for `NUMERIC`,
in the output of `sqlc` and other generators,
and in the tutorials that today teach `int64` cents.
A new type changes what Go programs do in a way that
a package is unlikely to achieve.

A built-in type also ends the fragmentation that
[@typeless](https://github.com/typeless) described on
[#19787](https://go.dev/issue/19787):
a pricing package built on one decimal library
and a ledger package built on another
can't exchange values without a string.
One type in the language is a standard that every package shares;
a library, however good, is one more contender.

A type also carries a weight that no library can.
A language's predeclared types are its statement of what it is for:
`chan` and `map` said that Go was built for servers,
`complex128` said that numerical work was in scope,
and nothing in Go today says money.
A library says a problem is supported;
a built-in type says the language was designed for it,
and that is how it is read by the people choosing a language
for a bank, an exchange or a payments platform.
C#'s built-in `decimal` is part of why C# is taken for granted
as a language for financial systems.

That audience is deciding now.
Teams moving systems off COBOL and off Java are evaluating target
languages, and both of those languages answer
"how do I do money?" without a workaround.
A language that answers "import a package and write `.Mul`"
loses that comparison before the rest of its merits are heard.
Built-in decimal types won't single-handedly win the finance sector,
but they will move it in Go's direction in a way that a library won't.

#### The decision is one-way

Once code, drivers and tutorials are written against
a decimal struct in the standard library,
a built-in type would have to justify itself as a second way
to do the same thing, a bar it would very likely never clear.
Adopting [#82668](https://go.dev/issue/82668) is therefore
not a smaller step toward decimal types;
it is very likely a decision that Go will never have them.
That may be the right decision,
but it should be made as that decision.
Third-party arbitrary-precision libraries are not affected either way:
they serve different needs and coexist with built-in types,
as `math/big` coexists with `int64`.

#### The cost

The language change is paid by the Go team:
a numeric kind threaded through the specification, the type checkers,
the compiler, the runtime and the standard library,
built and maintained once
(see [Implementation](#implementation)).
The fork shows the extent of that work.
The library's shortfalls are paid by every user,
in every line of decimal arithmetic,
for as long as the language exists.

#### The libraries that exist

The Go ecosystem already has several decimal libraries,
and each is evidence for the argument above
rather than against it:

- [`shopspring/decimal`](https://github.com/shopspring/decimal),
  arbitrary precision using `*big.Int`, by far the most used.
- [`cockroachdb/apd`](https://github.com/cockroachdb/apd),
  arbitrary precision, used in CockroachDB.
- [`ericlagergren/decimal`](https://github.com/ericlagergren/decimal),
  arbitrary precision, designed for correctness.
- [`woodsbury/decimal128`](https://github.com/woodsbury/decimal128),
  fixed-size IEEE 754 decimal128.
- [`migueldecimal128/decimal128-go`](https://github.com/migueldecimal128/decimal128-go),
  fixed-size IEEE 754 decimal128, verified against decTest,
  IBM Haifa's FPgen and Intel's test vectors.
- [#82668](https://go.dev/issue/82668),
  a proposed `math/decimal` with value semantics and a fast path.
  It is the strongest form of the library answer.
  Its disabled `==` and string constants are the shape the language forces on it;
  omitting the IEEE special values and allowing unbounded scale
  are its own choices.

The fixed-width libraries show that an IEEE decimal library can be built well in Go,
and they still have every gap listed above,
because the gaps belong to the language, not to the library.

### Precedent in other languages

**C23** added `_Decimal32`, `_Decimal64`, and `_Decimal128`
as built-in types (TS 18661-2).
These are the closest precedent to this proposal:
fixed-size, IEEE 754, operator support,
and part of the core language rather than a library.
Like this proposal, C23 leaves the in-memory encoding to the implementation;
GCC uses BID on x86 and Arm and DPD on IBM hardware.
The key difference is that C23 supports all five IEEE 754 rounding modes
via `fesetround()`, while this proposal follows Go's float64 precedent
of using round-to-nearest-even only.

**C#** has a built-in `decimal` type (128-bit, 28–29 significant digits)
with full operator support.
It is the success story for built-in decimal types:
widely used in finance, e-commerce, and business applications.
C#'s `decimal` is not IEEE 754 —
it uses a custom representation (96-bit integer + scale factor)
with a different exponent range than IEEE 754 decimal128.
This proposal's use of IEEE 754 gives it a standard interchange format
shared with databases, wire formats and other languages.

**Java** has `java.math.BigDecimal` (arbitrary precision, library type).
It is widely regarded as verbose and error-prone
because of method-call syntax:
`a.multiply(b).add(c.multiply(d))` instead of `a*b + c*d`.
Java's `BigDecimal` is the cautionary example
of decimal arithmetic without operator support,
and it is the situation Go users face today.

**Python** has `decimal.Decimal` (library type, configurable precision).
Python's operator overloading makes it ergonomic (`a * b + c`),
but the type is not built-in:
it requires an import and explicit construction from strings
(`Decimal("0.1")` rather than a literal).
Python's approach works well for Python
but is not available to Go,
which has no operator overloading.

**SQL** defines `DECIMAL`/`NUMERIC` as built-in types
with configurable precision and scale.
Every major database engine implements these natively.
Go programs that work with SQL databases
round-trip decimal values through strings or a library type;
built-in decimal types allow direct scanning.

**COBOL** has packed decimal as a core data type,
reflecting its origin in business computing.
COBOL remains dominant in financial systems
in part because decimal arithmetic is first-class.

### IEEE 754-2019 encodings

IEEE 754-2019 defines two encodings for decimal floating-point:

- **DPD** (Densely Packed Decimal): packs three decimal digits
  into 10 bits. IBM's decimal hardware operates on it.
- **BID** (Binary Integer Decimal): stores the coefficient
  as a binary integer, which ordinary integer instructions
  manipulate directly. Software implementations favour it.

Both encode the same values, signs and quanta.
The in-memory form is not part of the language, and no function exposes it:
each target uses the encoding its arithmetic works on,
laid out or XORed so that all bits clear means zero
(see [Design decisions](#design-decisions) items 9 and 10).
In software `decimal64` is BID XORed with the encoding of `0E+0`,
and `decimal128` is
[UBD](https://migueldecimal128.github.io/decimal128-www/whitepapers/ubd.html),
a layout of the same fields designed by Michael Howard,
in which the coefficient comes out with one mask, the exponent with one shift,
and all bits clear is already `0E+0`.
On the IBM targets both are DPD, XORed.
Explicit BID and DPD codecs in `math/decimal`
convert to and from either IEEE interchange encoding. The existing
`encoding/binary` and `gob` wire contracts explicitly choose BID, on every
target.

Key properties of the types:

| Property     | decimal64           | decimal128                |
|-------------|---------------------|---------------------------|
| Size        | 8 bytes             | 16 bytes                  |
| Coefficient | up to 16 digits     | up to 34 digits           |
| Exponent    | -398 to +369        | -6176 to +6111            |
| Max value   | 9.999...e+384       | 9.999...e+6144            |
| Precision   | ~16 decimal digits  | ~34 decimal digits        |

Both types support NaN (signaling and quiet),
positive and negative infinity, and positive and negative zero.

### Why not just decimal128?

Several commenters on [#19787](https://go.dev/issue/19787) suggested adding only `decimal128`.
We propose both `decimal64` and `decimal128` because:

1. **Storage.** `decimal64` is a single 64-bit word;
   `decimal128` is two.
   For applications that process millions of values
   (e.g., market data feeds, database columns),
   the 2x storage difference may matter.

2. **Consistency with IEEE 754.**
   Go already provides both `float32` and `float64`.
   Providing both `decimal64` and `decimal128`
   follows the same pattern.

3. **Marginal implementation cost.**
   The compiler, runtime, and standard library changes
   handle both sizes through the same code paths.
   Each width has its own kernel in `internal/bid`
   (`decimal64` BID from width-generic templates, `decimal128` UBD)
   and still needs its own boundary tests, ABI support and public API coverage.

We do not propose `decimal32` because its 7-digit precision
is too limited for most practical applications.

Michael Howard has since measured the performance case.
They ran five application programs,
the UW-Madison decimal benchmarks and Cowlishaw's telco,
as one Go program at either width on an Apple M3 Pro and an Intel Core i9
([#48](https://github.com/marcelocantos/go-decimal-proposal/issues/48)).
`decimal64` was faster on one (risk management, 3–5%),
level on two (euro conversion and banking)
and slower on two (tax preparation and telco, 10–31%).
As a geometric mean over the programs it took 6–7% longer than
`decimal128` stored as BID, and 5–15% longer than `decimal128` stored as UBD,
depending on how much of that was compiled inline.
In the toolchain measured, formatting widened a `decimal64` to `decimal128`
first, which accounts for part of the gap.
Microbenchmarks found the storage advantage real but narrow:
random lookups ran up to three times faster at 8 bytes per value
where that table fitted a cache level and the 16-byte one did not,
while sequential loops and sorting were level or favoured `decimal128`.
None of the five programs works on large in-memory columns,
the case named in point 1.

Michael Howard concludes that the measurements do not support
the performance argument for `decimal64`,
and suggests that the first release provide `decimal128`
with conversions to and from the decimal32 and decimal64
interchange encodings for compact storage,
and add `decimal64` when a measured workload needs it:
a released type cannot be withdrawn, and an omitted one can be added later.
This proposal keeps both widths, because both are implemented,
and removing one is the easier change if the review prefers `decimal128` alone.
[Open issue 1](#open-issues) records the question.

### Quantum preservation

IEEE 754 decimal types can retain trailing zeros in their representation,
subject to coefficient and exponent limits.
The values `1.0`, `1.00`, and `1.000` are numerically equal
but have distinct representations (different "quanta").
This is meaningful in financial contexts:
a price quoted as `"1.50"` should be formatted as `1.50`,
not `1.5`.

This proposal preserves quantum through:

- **Constants.** Real constants may carry a quantum
  attribute alongside its exact value (see [Constants](#constants)).
  `decimal64(1.50)`, `var d decimal64 = 1.50`,
  and `const c = 1.50; var d decimal64 = c` all yield `1.50`,
  in the declaring package or any other.
  `x := 1.50` does not, because the default type of a
  floating-point constant remains `float64`,
  which has no quantum to receive.
- **Formatting.** Decimal values print with their quantum by default:
  `fmt.Println(d)` prints `1.50`,
  and default text preserves value, sign and quantum for canonical finite
  values when parsed at the same width. NaN payloads and noncanonical
  encodings are not preserved by text.
  This is the decimal analogue of the shortest-round-trip rule
  that `%v` applies to binary floats.
  `decimal.Reduce(d)` strips trailing zeros for callers who want `1.5`.
- **Parsing.** `strconv.ParseDecimal("1.50", 64)` preserves the quantum.
- **Comparison.** `1.50 == 1.5` is true (numeric equality),
  but the formatting difference is preserved.
- **Map keys and hashing.** Values with different quanta
  but the same numeric value are treated as equal map keys,
  through numeric equality and normalization in the hash function.
  Updating an equal key can replace its stored representation: inserting
  `1.50` and then assigning with `1.5` can yield `1.5` when ranging the map.
  A NaN key cannot be retrieved by an ordinary lookup, even with itself.
  Applications that need representation identity need a separate key.

Crucially, quantum is not merely preserved through storage;
it follows the IEEE 754-2019 preferred-exponent rules through arithmetic.
For an exact result, multiplication adds the exponents of the operands:
`decimal64(1.50) * decimal64(1.20)` produces `1.8000`.
Addition and subtraction use the smaller exponent:
`decimal64(1.5) + decimal64(0.10)` produces `1.60`.
For a representable exact quotient, division uses the preferred exponent
(the difference of the operands' exponents) if it fits. Otherwise it chooses
the nearest exponent that represents the quotient within the format limits: `decimal64(1.00) / decimal64(4)` is `0.25`.
An inexact result is rounded to the full precision of the type
(16 or 34 digits), as IEEE 754 requires:
`decimal64(1) + decimal64(1e-20)` is `1.000000000000000`.
Quantum records a representation, not measurement certainty or business policy.
Multiplication can add unwanted display places, and rounding can discard
digits silently. Even an exact addition can require a coarser quantum:
`99999999999999.99 + 0.01` in decimal64 produces `100000000000000.0`.
Use explicit quantization for stored business scale and formatting for display.
The zero-value accumulation issue is fixed: `var total decimal64;
total += 19.99` gives `19.99`. This requires the XOR memory encoding in
[design decision 9](#design-decisions); GDB decodes it, and Delve does not yet.

### What does success look like?

This proposal succeeds if:

- Financial and business Go code can use `decimal64` and `decimal128`
  with the same ease and fluency as `float64`,
  using operators, constants, and standard formatting.
- Database drivers scan SQL `DECIMAL`/`NUMERIC` columns
  into native Go types and send them back, within the types' range.
- JSON APIs can round-trip decimal numbers of up to 34 digits
  without loss.
- The ecosystem converges on the built-in types,
  reducing fragmentation across `shopspring/decimal`,
  `cockroachdb/apd`, and other libraries.
- Above all, Go becomes a natural choice for financial software,
  alongside C#, COBOL, and SQL,
  rather than an outlier that requires workarounds.
  Today, teams building financial systems in Go
  must accept awkward ergonomics or choose another language.
  Built-in decimal types remove that barrier.

A value is exact when it is an integer coefficient of at most
16 or 34 digits times a power of ten in the format's range.
Within that envelope, which `decimal128` makes very large,
these types are exact; beyond it they round, as IEEE 754 specifies.

## Proposal

### New types

Two new predeclared types are added:

```
decimal64       the set of all IEEE 754-2019 64-bit decimal floating-point numbers
decimal128      the set of all IEEE 754-2019 128-bit decimal floating-point numbers
```

These are decimal floating-point types.
Together with the existing `float32` and `float64`,
they form the set of floating-point types in Go.

### Operators

The following operators work with decimal types,
using IEEE decimal arithmetic and comparison:

- Arithmetic: `+`, `-`, `*`, `/`
  (unary `+` and `-` also work).
- Comparison: `==`, `!=`, `<`, `<=`, `>`, `>=`.
- Assignment: `=`, `+=`, `-=`, `*=`, `/=`.

The `%`, bitwise, and shift operators are not supported,
consistent with binary floating-point types.

### Constants

No new constant kind is introduced.
Decimal constants use the existing floating-point constant kind,
and the default type of an untyped floating-point constant
remains `float64`.

```go
var d decimal64 = 3.14    // floating-point constant assigned to decimal64
const c = 2.718           // untyped floating-point constant, default type float64
var e decimal128 = c      // c is representable as decimal128
```

**Quantum attribute.**
A real numeric constant may carry an optional decimal exponent alongside its
value. The attribute affects decimal conversion and typed decimal arithmetic,
not comparisons, default types or existing nondecimal arithmetic.
`1.50` has value 3/2 and quantum −2; `150` has quantum 0;
`1.5e3` has quantum 2.

For untyped arithmetic, “finite decimal expansion” must be distinguished from
“exact rational value”. `1.0 / 3.0` is the exact rational 1/3; it has no finite
decimal expansion, so no exponent holds it exactly. It keeps the quantum
`q(x)-q(y)` and is not rounded until conversion.

The following table gives the propagation rules.
The fork implements them, and its tests cover each row.
Here `q(x)` denotes a present quantum.

| Constant form | Quantum rule |
|---|---|
| Decimal floating literal | Exponent part minus the number of fractional digits. |
| Integer literal of any radix, rune literal, `iota`, integer-valued constant built-ins such as `len` | Zero. Repeated `const` expressions are evaluated anew with the current `iota`. |
| Hexadecimal floating literal | Absent. |
| Comparisons and other nonnumeric results | No quantum. |
| Naming, parentheses, export/import | Preserve the attribute, including multiple-name declarations. |
| Unary `+` and `-` on a real constant | Preserve the attribute. Zero has no sign in the constant system. |
| Untyped real `+` or `-`, with both quanta present | Use the smaller quantum. |
| Untyped real `*`, with both quanta present | Add the quanta. |
| Non-integer untyped real `/`, with both quanta present | If the quotient has a finite decimal expansion, use the largest exponent no greater than `q(x)-q(y)` at which its coefficient is integral. Otherwise use `q(x)-q(y)`, IEEE 754's preferred exponent for a quotient, so that `1.00 / 3 * 3` is `1.00`. For a zero quotient use `q(x)-q(y)`. |
| Typed integer arithmetic, integer division, remainder, bitwise operations, integer shifts | Use quantum zero for the integer result. A shift has no IEEE decimal preferred-exponent rule. |
| Other real arithmetic with an absent operand quantum | The result has no quantum. |
| Conversion to an integer type | Use quantum zero for a legal conversion. |
| Conversion to a binary floating type | Discard quantum; a later decimal conversion starts from the rounded binary constant value. |
| Complex literals, complex arithmetic, `complex`, `real`, `imag` | No quantum is retained or recovered, even when the resulting value is real. |
| `min` or `max` on real constants | Use the selected operand's quantum; among equal values, the one IEEE 754-2019's totalOrder puts first (`min`) or last (`max`), as at run time. |
| Decimal conversion or typed decimal operation | Use the rules below; the resulting representable value carries its format exponent. |

**Decimal conversion.** Round the value to the destination's precision,
with ties to even; overflow is an error. For an exact conversion, retain
the supplied quantum if the coefficient fits the format's precision.
Otherwise use the exponent closest to the quantum, as parsing does at run
time. A constant without a quantum takes exponent zero if it is an integer
that fits, and otherwise the smallest coefficient that holds its value. An inexact
conversion uses the precision and exponent required by rounding, including
trailing zeros in its coefficient. Underflow may produce zero.
A decimal-to-decimal constant conversion starts from the already rounded
value and its quantum, not from its original source spelling.

The intended cross-package behavior is:

```go
// package prices
const Base, Other = 1.50, 2.00
const Twice = Base * 2
const Third = 1.0 / 3.0

// in an importing package
var p decimal64 = prices.Base          // 1.50
var q decimal64 = prices.Twice         // 3.00
var n decimal64 = -prices.Base         // -1.50
var r decimal64 = prices.Third         // 0.3333333333333333
var t decimal64 = prices.Other / 3 * 3 // 2.00
```

Both type checkers, export/import and the compiler must agree on value and
quantum for every row. An accessor alone does not establish that agreement.

**What `fmt.Println(1.10)` prints.**
`1.1`. With no decimal type in the context,
the constant takes its default type `float64`,
which has no quantum to receive;
this is the same mechanism by which `fmt.Println(1.0)` prints `1` today.
`fmt.Println(decimal64(1.10))` prints `1.10`.
This mirrors C#, where `1.10` is a `double` and `1.10m` is a scale-preserving
`decimal`, and Python and Java, where only `Decimal("1.10")`
and `new BigDecimal("1.10")` keep the scale.
SQL is the one widely used language in which an unsuffixed `1.10`
is a decimal; Go cannot follow it without changing the meaning
of every existing fractional literal.
A literal suffix giving a decimal default type,
by analogy with the imaginary suffix `i`, is deliberately left out
([design decision 11](#design-decisions)).

**Typed constants and representability.**
Typed decimal constant expressions are constant expressions.
Each operation on typed decimal constants is rounded to the type's precision,
as `go/types` and `cmd/compile` do for typed `float32` and `float64` constants,
so finite nonzero results are intended to agree with the same sequence
of rounded run-time operations, which are never fused. Constants retain Go's restrictions:
division by zero and nonfinite results are errors, and a constant zero
converts to positive zero. Run-time IEEE operations can instead produce
NaN, infinity or negative zero. Quantum is retained for constant zero,
but its sign is not. These are explicit exceptions to run-time parity.
Untyped constant expressions stay exact until they are converted,
so the author chooses by typing the constant or not:

```go
const a decimal64 = 1
const b = a / 3 * 3             // 0.9999999999999999, as at run time
const c decimal64 = 1.0 / 3 * 3 // 1.0: exact, then converted
```

The rounding here is to the type's 16 or 34 digits.
Rounding to a business precision such as cents is a `Quantize` call,
which happens at run time.

A constant `x` is representable by a decimal type `T`
if `x` can be rounded to `T`'s precision
(16 or 34 significant decimal digits, round to nearest even)
without overflow.
`decimal64(1.0/3.0)` is therefore legal and yields
`0.3333333333333333`, while `decimal64(1e400)` is a compile-time error,
matching the behaviour of `float64(1e400)`.

### Conversions

Conversions between numeric types follow Go's existing rules:

```go
var f float64 = 3.14
var d decimal64 = decimal64(f)      // binary-to-decimal conversion
var g float64 = float64(d)          // decimal-to-binary conversion
var d128 decimal128 = decimal128(d) // widening
var d64 decimal64 = decimal64(d128) // narrowing (may lose precision)
var i int = int(d)                  // truncation toward zero
var d2 decimal64 = decimal64(42)    // integer to decimal
```

Conversions between binary and decimal floating-point
may lose precision due to differences in radix representation.
A non-constant binary value converts to the decimal value nearest
to its exact binary value, rounded to the destination's precision,
as IEEE 754-2019 specifies:
`decimal128(f)` for `f := 0.1` is `0.1000000000000000055511151231257827`,
while `decimal128(0.1)` with a constant operand is exactly `0.1`.
Converting a decimal value to an integer type truncates toward zero;
the result for values out of range or NaN is implementation-dependent,
as it is for binary floats.
Widening `decimal64` to `decimal128` is exact and preserves the quantum;
narrowing rounds to nearest even.

### Standard library additions

The following standard library changes are included:

The shape below follows the decisions in
[Design decisions](#design-decisions), and is what the fork implements.

**`strconv`**: `ParseDecimal(s string, bitSize int) (decimal128, error)`,
`FormatDecimal(d decimal128, fmt byte, prec, bitSize int) string`,
and `AppendDecimal`, which behave as `ParseFloat`, `FormatFloat` and
`AppendFloat` do, except where the quantum or the radix requires otherwise.
`ParseDecimal` accepts what `ParseFloat` accepts: Go floating-point literal
syntax, with underscores where `ParseFloat` allows them and hexadecimal
mantissas with a binary exponent, and `NaN`, `Inf` and `Infinity`, each with
an optional sign. A sign before `NaN` is accepted, as IEEE 754-2019 clause
5.12.1 requires and `ParseFloat` does not, and is not kept
([#42](https://github.com/marcelocantos/go-decimal-proposal/issues/42)). A decimal numeral keeps the quantum of its digits.
A hexadecimal one is rounded once from its exact binary value and takes the
quantum a constant without one takes: exponent 0 for an integer that fits,
otherwise the smallest coefficient (`0x1p-2` is `0.25`).
There is no signalling NaN spelling and no payload, as for floats
([open issue 7](#open-issues)).
A bitSize other than 64 is taken as 128, as `ParseFloat` takes one other than
32 as 64.
`ParseDecimal` rounds, rather than truncates, excess digits.
A value too large for the type returns a signed infinity and `ErrRange`,
and one too small rounds to a subnormal or zero without an error,
as `ParseFloat` does.
`FormatDecimal` panics for a bitSize other than 64 or 128, as `FormatFloat`
does for one other than 32 or 64, and at bitSize 64 it converts the value to
`decimal64` first, as `FormatFloat` converts to `float32` at 32.
Its formats are a float's but `x` and `X`: `b`, `e`, `E`, `f`, `g` and `G`;
any other byte gives `%` and the byte, as for `FormatFloat`. `'b'` writes the
coefficient and the decimal exponent of its last digit, `150e-2` for `1.50`:
a float's `'b'` writes its integer significand and a power of two, and a
decimal's radix is ten. There is no hexadecimal output: IEEE 754-2019
defines hexadecimal text for binary formats only (clauses 5.4.3 and 5.12.3),
most decimal values have no finite binary fraction, and hexadecimal text has
no place for the quantum. `ParseDecimal` still reads hexadecimal numerals,
because it accepts what the language accepts as a floating-point literal.
With `prec` of −1 the decimal formats write every digit of the coefficient,
where for a float they write the fewest digits that round-trip: a decimal's
digits are its quantum, and the quantum is part of what round-trips.
With `g` it is the canonical string:
the coefficient digits with the quantum preserved,
in exponent form when the adjusted exponent is below −4
or at or above 6, as for a `float64`,
or when the quantum is above the units digit,
which fixed notation can't show: `1e+03` is not `1000`.
So `1234567.89` formats as `1.23456789e+06`, as a `float64` does.

**`fmt`**: Decimal types support a float's verbs but `%x` and `%X`: `v`,
`b`, `e`, `E`, `f`, `F`, `g` and `G`, with `%b` as `strconv`'s `'b'`, and the
flags, width and precision a float takes.
`go vet` accepts the same verbs and reports `%x` and `%X`.
Scanning a decimal accepts what scanning a float accepts, including the
`1.2p4` form, whose product is formed exactly and rounded once.
`%v` and `%g` without a precision print the canonical string
(`1.50` for a value with quantum −2).
A precision quantizes the output as it does for floats:
`%.2f` of `1.5` is `1.50`. This changes the text, not the stored value.
Default round-trip guarantees cover canonical finite encodings, including
signed zero, not NaN payloads, signaling state or noncanonical encodings.
For example, a NaN with bits `7c00000000000123` formats as `NaN` and
parses as `7c00000000000000`.
The `#` flag keeps its float meaning.

**`math`** is unchanged. The complex types add nothing to `math`,
keeping their functions in `math/cmplx`; the decimal types keep theirs,
the counterparts of `Float64bits` included, in `math/decimal`.

**`math/decimal`** (new package): functions generic over
`Decimal interface { ~decimal64 | ~decimal128 }`:
`Abs`, `Ceil`, `Floor`, `Trunc`, `Round`, `RoundToEven`,
`Quantize`, `SameQuantum`, `Reduce`, `FMA`, `Mod`, `Remainder`,
`Copysign`, `Signbit`, `Dim`, `NaN`, `Inf`, `IsNaN`, `IsInf`.
`Quantize(x, y, rd)` rounds to the quantum of `y` in the
`RoundingDirection` `rd`, which every call names, including the directed
and half-away directions that the operators do not provide.
For fixed-scale arithmetic it adds what IEEE 754 leaves out:
`QuoQuantize`, which divides and rounds once to a given quantum
(SQL's division to a scale, Java's `divide(divisor, scale, mode)`),
`Decompose` and `Compose`, which convert between a value and its
coefficient and exponent, and two rounding directions of the General
Decimal Arithmetic: `RoundAwayFromZero`, which rounds every inexact
magnitude up, and `Round05Up`, which makes a later rounding to fewer
digits give the result of rounding once.
`RoundingDirection`'s five IEEE 754-2019 directions have the standard's
names (`RoundTiesToEven`, …) and `math/big.RoundingMode`'s values.
Each arithmetic function computes in the format of its type argument.
The package also has the operations of IEEE 754-2019 beyond arithmetic:
`Sqrt`, `Ldexp`, `Logb`, `Ilogb` and `Nextafter` (clauses 5.4.1, 5.3.3
and 5.3.1, which the standard requires), and `Exp`, `Log`, `Log10`, `Pow`,
`Pown`, `Rootn` and `Compound` (clause 9.2).
It has the comparison and classification operations the standard requires
(clauses 5.10 and 5.7.2): `TotalOrder` and `TotalOrderMag`, with
`TotalCompare` and `TotalCompareMag` for `slices.SortFunc`, `Class`, the
predicates `IsFinite`, `IsZero`, `IsNormal`, `IsSubnormal`, `IsCanonical` and
`IsSignaling`, and the constant `Radix`.
`min` and `max` are IEEE 754-2019's minimum and maximum (clause 9.6). Its
other six (minimumNumber, maximumNumber and the four magnitude forms) are not
proposed: `math` has none of them for floats, nothing in them depends on the
radix, and a program can write each from `IsNaN`, `Abs`, `min` and `max`.
Each function with a `math` counterpart takes its name, argument order and
special cases: `Ldexp(frac, exp)` is frac × 10^exp, IEEE's scaleB in the
format's radix, as `math.Ldexp` is frac × 2^exp; `Logb` returns the decimal
type and `Ilogb` an `int`, with `math.Ilogb`'s special cases; and
`Nextafter(x, y)` is `math.Nextafter`'s, so IEEE's nextUp and nextDown are
`Nextafter` toward an infinity, and `Nextafter(x, x)` is `x`.
The limit constants `MaxDecimal64`, `SmallestNonzeroDecimal64`,
`MaxDecimal128` and `SmallestNonzeroDecimal128` correspond to `math`'s.
`Pown`, `Rootn`, `Compound` and the payload functions have no `math`
counterpart; whether the proposal keeps them is an [open issue](#open-issues).
All of them are correctly rounded: the result is the value of the type
nearest the exact one, with ties to even, so every implementation gives
the same bits.
An exact result has the exponent the standard prefers:
`Sqrt(2.25)` is `1.5`, `Pown(1.5, 2)` is `2.25` and `Log10(1000)` is `3`.
`Compound(x, n)` is (1+x)^n without the rounding of 1+x,
for a rate too small for the sum to hold.
A signaling NaN is invalid even where a quiet one is passed over,
so `Pow(sNaN, 0)` is a NaN while `Pow(NaN, 0)` is 1.
These functions take from 0.26 to 3.4 microseconds on the measured operands
and do not allocate on them;
the rare result that needs a third attempt at higher precision
takes memory from the heap.
They have had two tuning passes.
The package provides the counterparts of `Float64bits`, width-specific
interchange codecs:
`BID64bits`, `BID64frombits`, `BID128bits`, `BID128frombits`,
`DPD64bits`, `DPD64frombits`, `DPD128bits` and `DPD128frombits`.
`Float64bits` returns a float's memory form and its IEEE encoding at once; a
decimal has two IEEE encodings, so the caller names one, and its memory form
is not specified, so nothing returns it.
For decimal128 the words are high word first, as `math/bits` orders a
`(hi, lo)` pair, and as for a float they do not depend on byte order.
A codec preserves the IEEE value, quantum and NaN payload. Where the target
computes in the codec's encoding (BID for `decimal64`, except on `ppc64le`,
and DPD for both widths on `ppc64le`) it also preserves every encoding bit;
otherwise it can canonicalize non-canonical encodings.
The exact set is open to review.
The package is separate from `math` as `math/cmplx` is.
It is generic, rather than limited to `decimal128` as `math` is to `float64`,
because results depend on the format: the preferred exponent, and whether
a coefficient fits (`Quantize` gives NaN when it does not), differ between
the widths, so computing in `decimal128` and narrowing would give other
results.

**`reflect`**: `Decimal64` and `Decimal128` added to `Kind`,
appended after `UnsafePointer`; no existing `Kind` value changes.
`Value.Decimal()`, `Value.SetDecimal()` and `Value.CanDecimal()` methods,
following the complex family, and `Value.OverflowDecimal`, which reports
overflow as `OverflowFloat` does. `Type.Bits` returns 64 and 128.
`Type.OverflowDecimal` is added when the experiment graduates: `Type` is an
interface, and its methods cannot depend on `GOEXPERIMENT=decimal`.
`Value.IsZero` and `reflect.DeepEqual` compare numerically,
so `0.00` is zero and `1.0` equals `1.00`.

**`encoding/json`**: Marshal as a JSON number with every digit of the
coefficient, under JSON's own thresholds for floats (fixed notation from
1e-6 to below 1e21, `1234567.89` included), and in exponent form when the
quantum is above the units digit, so `1.50` round-trips as `1.50`; unmarshal preserves value and quantum
when both fit the destination format. Excess precision is rounded.
JSON syntax alone supplies no such precision or range bound. String tag support. NaN and infinities are an error,
as for floats.
See [open issue 6](#open-issues) regarding `decimal128`
as a possible bounded option for JSON number decoding.

**`encoding/binary`**: Read/write decimal types as their IEEE 754
interchange encoding (8 or 16 bytes) in the requested byte order,
most significant word first for `BigEndian`.

**`encoding/gob`**: one wire type, `decimal` (one of the reserved ids),
for both widths, as `float` serves both float widths. A value is sent
widened to `decimal128`, which is exact and keeps the quantum, as its BID
encoding: the high word byte-reversed, as a float's bits are, then the low
word. Either decimal type receives it; into `decimal64` it rounds, and a
finite value beyond the largest `decimal64` fails, as for `float32`.
A field is omitted only when it is `0E+0`. A float field is omitted when it
equals zero; a decimal `0.00` equals zero too, and omitting it would lose
its quantum, so the test is of the representation, and it keeps `-0` too.

**`encoding/xml`**: Marshal/unmarshal decimal types using the canonical string.

**`database/sql`**: Scan decimal columns from strings, byte slices,
integers and floats.
A decimal parameter becomes its canonical string, the text a float gets
from `'g'` at precision −1, which keeps a positive quantum (`1.5e+03`).
It is a string, not a float64 `driver.Value`, because there is no decimal
`driver.Value` type and float64 would change the value.
Scanning binary floats cannot recover the original decimal input, and SQL
values outside the destination's precision or range cannot round-trip exactly.
Driver and schema behavior need separate tests; column scale is not a
guarantee made by the Go type.

**`cmp`**: `decimal64` and `decimal128` added to the `Ordered` constraint,
as its documentation already anticipates.

**`sort`**: no additions; `slices.Sort` covers decimal slices through `cmp.Ordered`.

**`text/template`** and **`html/template`**: Decimal type support
in template evaluation, including numeric comparison across widths.

### Size and alignment

```
type                                      size in bytes
decimal64                                 8
decimal128                                16
```

Alignment is target-dependent; size does not imply alignment.
The reviewed darwin/arm64 compiler aligns both types to 8 bytes.
No 16-byte alignment guarantee for decimal128 is proposed here.
The ABI matrix still needs verification on the other supported targets.

### Interaction with other language features

**Type switches and type assertions.**
Decimal types work in type switches and type assertions
like any other concrete type:

```go
switch v := x.(type) {
case decimal64:
    fmt.Println(v + 1)
case decimal128:
    fmt.Println(v + 1)
}
```

**Generic constraints.**
`decimal64` and `decimal128` satisfy the `cmp.Ordered` constraint
and can be used with generic functions whose type sets include them.
Existing custom numeric type sets do not acquire decimals automatically.
Custom constraints can include decimal types:

```go
type Decimal interface {
    decimal64 | decimal128
}
```

**`unsafe.Sizeof`.**
Returns 8 for `decimal64` and 16 for `decimal128`,
consistent with their fixed-size representations.

**`go/constant`.**
Typed decimal constants use the existing `constant.Float` kind.
Untyped values remain exact rationals; typed decimal operations round to
representable values, which can themselves be stored as exact rationals.
`go/constant` needs an accessor for optional quantum, for example
`Quantum(x Value) (exp int, ok bool)`, and propagation through its operations.
The type checkers apply typed decimal rounding. The table in
[Constants](#constants) specifies the proposed division of behavior.
Agreement between `go/types`, `cmd/compile/internal/types2`, export/import
and the compiler back end must be tested; sharing metadata is not proof
that they agree.

**`reflect.DeepEqual` and `reflect.Value.IsZero`.**
Use numeric comparison, not bitwise comparison,
so `decimal64(1.0)` and `decimal64(1.00)` are DeepEqual
despite having different bit representations,
and a value parsed from `"0.00"` reports `IsZero`.

### Language spec changes

The following changes to the
[Go language specification](https://go.dev/ref/spec)
are required. The type, comparison, conversion and size entries
are implemented in the [fork](https://github.com/marcelocantos/go/tree/decimal),
and so are the constant entries, which describe the design adopted on 2026-10-27.

**Numeric types.** Add after the `float32`/`float64` entries:

> ```
> decimal64   the set of all IEEE 754-2019 64-bit decimal floating-point numbers
> decimal128  the set of all IEEE 754-2019 128-bit decimal floating-point numbers
> ```
>
> The types `float32` and `float64` are binary floating-point types
> that use a base-2 representation.
> The types `decimal64` and `decimal128` are decimal floating-point types
> that use a base-10 representation as defined by IEEE 754-2019.
> Decimal floating-point types can represent decimal fractions exactly
> within their coefficient and exponent limits,
> unlike binary floating-point types
> where values such as 0.1 have no exact representation.
> Both binary and decimal floating-point types
> support the same arithmetic and comparison operators.

**Predeclared identifiers.** Add to the Types line:

> ```
> complex64 complex128 decimal64 decimal128 error float32 float64
> ```

**Constants.** Add to the Constants section:

> A real numeric constant may have an optional quantum: an integer
> recording a decimal exponent. Literal and expression propagation follow
> the table in [Constants](#constants). The attribute does not change the
> value of an untyped constant, its default type or its comparison behavior.
>
> An operation on constants of a decimal floating-point type rounds to
> that type with ties to even and uses the IEEE preferred exponent subject
> to the format's precision and exponent limits. Constant division by zero
> and results that would be nonfinite are illegal. A constant zero has no
> sign and converts to positive zero, retaining a representable quantum.
> Untyped arithmetic remains exact, including rational results without
> finite decimal expansions.

This is draft spec wording. The final edit should fold the propagation
table and the constant conversion rules into the spec's text on constant
expressions, alongside its sentence that they are evaluated exactly.

**Representability.** Add to the rules:

> `x` is representable by a value of type `T` if `T` is a decimal
> floating-point type and `x` can be rounded to `T`'s precision
> (16 or 34 significant decimal digits, to nearest even) without overflow.

and to the examples table:

> ```
> 1.23                decimal64   1.23 is in the set of decimal64 values
> 1.0/3.0             decimal64   rounds to 0.3333333333333333
> 1e400               decimal64   overflows decimal64
> ```

**Conversions of constants.** Add to the Conversions section:

> When a constant `x` is converted to a decimal floating-point type `T`,
> the value is rounded to nearest, ties to even, at `T`'s precision.
> Overflow is illegal. An exact conversion retains the quantum if it fits;
> otherwise it uses the exponent closest to the quantum. A constant without
> a quantum has exponent zero if it is an integer that fits, and otherwise
> the smallest coefficient that holds its value. An inexact conversion
> uses the exponent required by precision and range, without reducing
> trailing zeros. Constant zero converts to positive zero.

**Floating-point operators.** Add to the paragraph on fused operations:

> Operations on decimal floating-point types are never fused:
> each rounds its result to the type.

Fusing would change the quantum as well as the value (`x*x - z` is zero with
exponent −15 rounded separately and `1E-30` fused, for `x` =
`1.000000000000001` and `z` = `1.000000000000002`), and IEEE 754-2019 clause
10.2 forbids using an assigned variable's wider precursor in place of its
stored value. `decimal.FMA` gives a fused result.

**The zero value.** Add to the section on the zero value:

> The zero value of a decimal floating-point type
> is the result of converting the integer constant `0` to that type,
> and so has quantum 0.

**Comparison operators.** Add after the floating-point bullet:

> Decimal floating-point types are comparable and ordered.
> Two decimal floating-point values are compared
> as defined by the IEEE 754-2019 standard.

**Conversions between numeric types.** Add:

> When converting between binary floating-point types
> (`float32`, `float64`)
> and decimal floating-point types
> (`decimal64`, `decimal128`),
> the result is rounded to the precision of the destination type.
> Such conversions may lose precision
> due to differences in radix representation;
> for example, the decimal value 0.1
> has no exact binary floating-point representation.

**Min and max.** Add after the table of floating-point rules:

> For decimal floating-point arguments, values that are equal may still
> differ in their quantum, as `1.0` and `1.00` do. Among them, as negative
> zero is smaller than zero, the order is the totalOrder of IEEE 754-2019:
> `min` returns the one with the smaller exponent and `max` the one with
> the larger if they are positive, and the reverse if they are negative.

So `min(1.0, 1.00)` and `min(1.00, 1.0)` are both `1.00`, `max` of either
is `1.0`, and `min(-1.0, -1.00)` is `-1.0`. This is the float rule, under
which `-0` is smaller than `+0`, extended to the quantum by IEEE's own order
of cohort members; it applies at run time and in constants alike, and `min`
and `max` stay commutative and associative with no decimal exception.

**Manipulating complex numbers.** The arguments of `complex` are of a
binary floating-point type, and `real` and `imag` return one:

> There is no complex type with decimal floating-point constituents, so the
> arguments of `complex` cannot be of a decimal floating-point type.

No complex decimal format exists, and this proposal adds decimal types only.
The `Float` type-set example's comment becomes "all binary floating-point
types".

**Size and alignment guarantees.** Update the table:

> ```
> uint64, int64, float64, complex64, decimal64     8
> complex128, decimal128                           16
> ```

## Design decisions

Recorded on 2026-10-27, after the
[audit](docs/audits/deep-dive-2026-10-27.md) of the first implementation.
Each entry states the decision, the reason, and whether the fork
implements it yet. Reviewers who disagree with a decision should say so
on [#19787](https://go.dev/issue/19787); the point of recording them
is that each is now a single answer applied everywhere,
rather than something the implementation decides by accident.

One rule governs these decisions and any still to be made.
The decimal types behave as Go's binary floating-point types do,
in the language, the runtime and the standard library,
in every observable respect, unless there is a good reason for them to differ.
A good reason follows from what decimals are: they carry a quantum
(IEEE 754-2019 cohorts), their radix is ten,
or an IEEE 754-2019 decimal clause requires something different.
Implementation convenience, performance and preference are not.
Floats have one cohort, the two zeros, which are equal and yet distinct;
whatever floats do with `-0` and `+0`,
the decimal types do with every cohort, and that is not a divergence.
Each divergence states its reason where it is specified;
an undocumented divergence is a defect.
As with Go's floats, there is no dynamic rounding environment
and there are no status flags.
The [design document](design/19787-decimal.md#design-decisions) lists every
divergence it specifies with its reason, and every rule that applies the
floats' treatment of `-0` and `+0` to every cohort.

1. **Constants carry quantum; untyped values stay exact fractions.**
   Untyped constants remain the exact rationals they are today.
   The propagation table in [Constants](#constants) defines where quantum
   is retained, reset or absent. Decimal conversion and typed decimal
   arithmetic consume it; other numeric behavior is unchanged.
   Reason: it gives `var d decimal64 = 1.50` the quantum `1.50`
   without changing the meaning of any existing program,
   survives package boundaries and named constants,
   and lets `go/types` and the compiler share one definition.
   The alternatives were a new constant kind (a far larger change to
   `go/constant` and the spec) or no quantum in constants at all
   (which would make `1.50` indistinguishable from `1.5` at compile time).

   Typed decimal constants round after each operation, as typed float
   constants do in `go/types` and `cmd/compile`; this was decided on
   2026-11-01.
   Untyped constants are unaffected, so typing a constant is how an author
   asks for the rounding that run-time code would do.
   Reason: finite nonzero results should agree with the same sequence of
   rounded run-time operations. Constant zero signs, division by zero and
   nonfinite results have the exceptions stated in [Constants](#constants).
   The spec's sentence that constant expressions are always evaluated exactly
   does not describe what those type checkers do for typed floats,
   so the spec change above states the decimal rule explicitly.

   *Status:* implemented. `go/constant` carries the quantum and reports it
   through `constant.Quantum`. Both type checkers and the compiler encode
   decimal constants through one shared package, `internal/constdecimal`,
   which folds typed decimal operations through the kernel.
   Export data carries the quantum, so every row of the cross-package
   example above holds, and so do multiple-name declarations,
   negated named constants and `T(1.50)` for a type parameter `T`,
   while `T(float64(0.1))` converts from the `float64`.
   `const a = decimal64(1.50) * 2` is a constant with the value `3.00`
   in both type checkers.

2. **Default output preserves the quantum.**
   `%v`, `%g`, `strconv.FormatDecimal`, JSON, XML and `database/sql` print `1.50`
   for a value with quantum −2; `strconv.ParseDecimal` of that string
   returns the same value, sign and quantum for canonical finite values
   parsed at the same width. Text does not preserve arbitrary NaN payloads
   or noncanonical encodings.
   Reason: `%v` for floats prints the shortest string that round-trips
   the value; for a decimal the shortest string that round-trips the
   value and quantum is the coefficient with its exponent. This is an
   additional observable property, with the text exceptions stated above.
   Keeping the quantum is what IEEE 754's `convertToDecimalCharacter`,
   Java `BigDecimal`, Python `Decimal` and C# `decimal` do; the layout
   follows Go's floats instead. `println`, `%v`, `%g` and
   `strconv.FormatDecimal(d, 'g', -1, …)` write one form, laid out as a
   `float64`'s shortest form is: fixed notation unless the exponent of the
   leading digit is below −4 or at least 6, and otherwise a lowercase `e`
   with at least two exponent digits (`1e-05`, `1.23456789e+06`), with
   `+Inf` and `-Inf`. The one difference is the quantum, which a float
   doesn't have: every coefficient digit is written, and a quantum above
   the units digit, which fixed notation can't show, forces the
   exponential form (`1e+02` is not `100`). JSON writes a decimal with the
   thresholds it uses for a float (decision 8), so `1234567.89` is
   `1234567.89` there.
   Each member of a cohort has its own digits: the coefficient 1000000 with
   exponent 0 prints as `1.000000e+06` and `1E+6` as `1e+06`.
   Callers who want `1.5` apply `decimal.Reduce`, the IEEE `reduce` operation.
   The `#` flag keeps its float meaning, and `IsZero`, `omitempty`
   and `DeepEqual` are numeric.
   *Status:* implemented, `database/sql` included.

3. **Helper functions live in `math/decimal`.**
   Nothing is added to `math`: the generic arithmetic helpers and the
   width-specific encoding codecs, the counterparts of `Float64bits`, live in
   the new `math/decimal` package,
   and `sort` gains nothing.
   Reason: a separate package for a family of types follows `math/cmplx`,
   and the complex types add nothing to `math`, not even bits functions.
   The functions are generic over both widths, where `math` is
   `float64`-only, because a decimal result depends on its format:
   preferred exponents and what fits differ between the widths.
   Each function with a `math` counterpart has its name and special cases
   (`Ldexp`, `Logb`, `Ilogb`, `Nextafter`, not IEEE's `scaleB`, `logB`,
   `nextUp` and `nextDown`).
   *Status:* implemented. `math` is unchanged, `math/decimal` holds the arithmetic helpers as generic functions,
   and `sort` has no decimal additions.

4. **Operators round to nearest, ties to even; nothing else.**
   Directed rounding and round-half-away live in `math/decimal`
   as explicit functions. Signalling NaN is accepted as input and
   quieted. A NaN operand propagates as it does in `float64`:
   the result is that NaN made quiet, with its sign and payload
   (IEEE 754-2019 clause 6.2.3). Of several NaN operands,
   the first signalling one wins, otherwise the first
   (the General Decimal Arithmetic rule).
   A NaN created by an invalid operation is the canonical quiet NaN.
   Conversions to and from `float64` and text do not carry payloads
   ([open issue 7](#open-issues)).
   Reason: this is the `float64` precedent; dynamic rounding modes
   are global state Go does not have, and the financial half-up case
   is a rounding *operation* (`Round`, `Quantize`), not a mode.
   What such an operation takes is IEEE 754-2019's
   rounding-direction attribute (clause 4.3), so `math/decimal`'s
   `RoundingDirection` and its directions have the standard's names
   (`RoundTiesToEven`, `RoundTowardZero`, …) and `math/big`'s values;
   `math/big` is not an IEEE implementation, and the
   [design document](design/19787-decimal.md#4-rounding-directions-and-snan)
   records the divergence from its names.
   `Quantize` and `QuoQuantize` take the direction at every call,
   because `Quantize(x, 0.01)` would not say that it rounds ties to even.
   Payload propagation follows the same precedent and IEEE's
   recommendation; see [open issue 7](#open-issues) for what remains open.
   *Status:* implemented for the operators, which round once,
   to nearest with ties to even; signalling NaN is quieted,
   and payloads and signs propagate as described.
   The kernel implements IEEE's five directions and two of the General
   Decimal Arithmetic's, `RoundAwayFromZero` and `Round05Up`.
   Explicit rounding is public through `decimal.Quantize`
   and `decimal.QuoQuantize`.

5. **Conversions are correctly rounded from the exact source value.**
   A non-constant `float64` converts to the decimal nearest its exact
   binary value at the destination's precision; constants convert
   exactly when representable, so `decimal128(0.1)` is `0.1` and `decimal128(f)` for a
   variable holding `0.1` is `0.1000000000000000055511151231257827`.
   Decimal to integer truncates toward zero and is
   implementation-dependent out of range or for NaN, as for floats.
   Reason: a conversion of a value is a conversion of *that* value;
   converting the shortest printed decimal string can choose a different
   decimal value. For finite `float64` values, the intended round-trip
   property is `float64(decimal128(f)) == f`, with explicit conversions.
   That property alone does not distinguish the two conversion policies;
   correct rounding from the exact source value does.
   *Status:* implemented for non-constant values and for constants
   of a concrete decimal type or a type parameter, through the kernel.

6. **Both `decimal64` and `decimal128`; no `decimal32`.**
   Reason: see [Why not just decimal128?](#why-not-just-decimal128),
   which also gives the application measurements of
   [#48](https://github.com/marcelocantos/go-decimal-proposal/issues/48),
   in which `decimal64` was slower than `decimal128` on average.
   Both widths require independent boundary and integration evidence.
   *Status:* implemented. `decimal64`'s arithmetic is generated from
   width-generic templates and works on BID; `decimal128`'s is the UBD kernel.

7. **Rollout behind `GOEXPERIMENT=decimal` and a `go.mod` version gate;
   public constants are appended, never renumbered.**
   `reflect.Kind` and `go/types.BasicKind` gain their new values after
   the existing ones.
   The order of `Kind` values is not a semantic property, so appending them
   is not a divergence from the floats.
   *Status:* implemented. The new kinds follow `UnsafePointer` in `reflect`
   and `UntypedNil` in `go/types`, so every existing value is unchanged.
   Decimal is opt-in. Build with `GOEXPERIMENT=decimal`;
   the types also require `go1.28` in `go.mod`. The new public declarations in
   `math/decimal`, `reflect`, `strconv`, `go/constant`, `go/types` and
   `debug/dwarf` are in files constrained by `goexperiment.decimal`.
   With the experiment off, the original `go/types` flags and public type
   universe remain unchanged. Standard-library implementation code uses private
   decimal access, available in either mode. Experimental API records live in
   `api/next/19787.txt`; the API checker verifies the off and on surfaces.

8. **Wire formats.**
   `encoding/binary` writes the IEEE interchange encoding in the
   requested byte order (most significant word first for `BigEndian`);
   `gob` has one wire type for both widths, as for floats, and writes the
   `decimal128` BID words, the high one byte-reversed and first;
   JSON writes a decimal as it writes a float, in fixed notation unless
   the absolute value is below 1e-6 or at least 1e21, keeps every
   coefficient digit, uses exponent form for a quantum above the units
   digit, and rejects NaN and infinities.
   Reason: these freeze on first release and must match the standard
   and each other.
   *Status:* implemented.

9. **The zero value is `decimal64(0)` or `decimal128(0)`.**
   `var total decimal64` has the value and quantum of `decimal64(0)`,
   so `total += 19.99` gives `19.99`, as `var total float64` would.
   Go's zero value is all bits clear, so all bits clear must mean `0E+0`.
   Otherwise the memory form is the implementation's choice, not part of the
   language, and no function exposes it.
   In software `decimal128` is stored as UBD, whose fields are the sign,
   the coefficient and the exponent itself rather than a biased one,
   so all fields clear is `0E+0` with no adjustment.
   `decimal64` has no such layout in 64 bits: one layout for every value
   needs 54 coefficient bits, 10 exponent bits and a sign, 65 in all.
   It is BID XORed with the encoding of `0E+0`, `0x31c0000000000000`.
   On the IBM targets both are XORed with the DPD encoding of zero,
   `0x2238000000000000` and `0x2208000000000000` in the high word of
   `decimal128` ([design decision 10](#design-decisions)).
   Explicit `math/decimal` codecs exchange either BID or DPD.
   `encoding/binary` and `gob` retain their explicit BID wire
   contracts. Arithmetic is unchanged.
   Reason: Go's spec says the zero value of a numeric type is `0`,
   and `0E+0` is what IEEE 754-2019 gives for converting the integer 0,
   so the zero value has the same exponent as `decimal64(1)`.
   IEEE 754-2019 defines no default value for a variable,
   and its encodings govern interchange.
   The alternatives were the plain encoding in memory,
   where the zero value is `0E-398` and `total` holds `19.99000000000000`,
   and treating a zero at the minimum exponent specially,
   which departs from IEEE's preferred exponent.
   The cost is that C code using `_Decimal64` can't share decimal values
   in memory without conversion,
   `unsafe` reinterpretation sees UBD or the XORed form,
   and debuggers that decode `DW_ATE_decimal_float` need the same conversion.
   *Status:* implemented, including debugger support for GDB.
   Go's GDB support script (`runtime-gdb.py`) has a decimal printer.
   It tells the stored layout from two runtime constants recorded in DWARF,
   undoes the XOR or decodes UBD, decodes BID or DPD itself, and prints the
   `fmt` form, quantum included,
   for locals and parameters in registers or on the stack, globals,
   struct fields, array, slice and map elements, and values behind pointers.
   It was tested live on linux/arm64 before `decimal128` moved to UBD;
   its UBD decoding is tested statically, as are linux/amd64 and linux/ppc64le.

10. **Decimal hardware on the IBM targets.**
    On `ppc64le` and `s390x` the compiler lowers decimal operators to the hardware's
    instructions, and a value in memory is its DPD encoding,
    XORed with the DPD encoding of `0E+0`, so an operator needs no change of encoding.
    The software milestone does not depend on it.
    The memory form is not part of the language:
    explicit codecs exchange BID or DPD on every target. The wire formats retain their
    explicit encoding contracts. Both encodings represent the same values and quanta.
    Reason: see [Native decimal hardware](#native-decimal-hardware).
    *Status:* implemented for `ppc64le` and verified under QEMU;
    see [Native decimal hardware](#native-decimal-hardware).
    Not implemented for `s390x`, whose decimal instructions QEMU doesn't emulate.

11. **No decimal literal suffix.**
    There is no suffix (such as `1.50d`) giving a floating-point constant
    a decimal default type, by analogy with the imaginary suffix `i`.
    An untyped constant already becomes a decimal, exactly and with its quantum,
    wherever a decimal is needed, so `var price decimal64 = 1.50`
    and `price * 1.10` need no marker.
    What a suffix would add is a decimal default type:
    `x := 1.50` gives a `float64` without one,
    and an untyped constant expression such as `1.50 / 3` is evaluated
    exactly as an untyped constant, not as a decimal.
    Reason: a suffix is new syntax, and it can be added later
    without breaking anything that adding it now wouldn't,
    since `1.50d` is a syntax error today and stays one until then.
    Leaving it out keeps the proposal to the types themselves,
    and the case for it can be made on its own, with experience of the types.
    *Status:* nothing to implement.

12. **gob keeps a zero's quantum.**
    gob omits a decimal struct field only when it is the zero value, `0E+0`.
    For a float it omits a field that equals zero, folding `-0` into `+0`;
    the decimal types do not fold their cohorts,
    so `0.00`, `0E+3` and `-0` are sent and arrive with their exponent and sign.
    Array elements and map entries are always sent, as for floats.
    Reason: the quantum. A float zero's sign is seldom data;
    a decimal zero's exponent is the scale the program chose,
    and a round trip through a struct field should not change it.
    This is a divergence from the floats, recorded as one.
    *Status:* implemented.

## Non-goals

This proposal adds numeric types and their language and library integration.
It does not supply money policy, enforced fixed scale or arbitrary precision.
Libraries can supply those abstractions with or without built-in decimals.

### Currency and money

A money type combines an amount with currency, permitted operations and
rounding policy. This proposal chooses none of those policies. Decimal
operators can round silently, overflow to infinity or return NaN; applications
must validate inputs, intermediate bounds and results.

A library can provide a fixed-size amount today. Built-ins add operators,
constants and numeric equality while preserving cohorts. A money library
may prefer explicit errors or canonical fixed-scale values instead.
Currency units, settlement scale, tax rules, exchange rates and allocation
belong in application or library contracts. They do not follow from radix 10.

### Fixed-point decimal

[#68272](https://go.dev/issue/68272) asks for fixed-point decimal types.
An IEEE decimal value can represent a fixed-scale amount within its
coefficient and exponent limits, but its type does not enforce that scale.
Addition, subtraction and multiplication by an integer retain it only when
the coefficient and exponent fit. The decimal64 carry
`99999999999999.99 + 0.01` yields `100000000000000.0`.
Quantizing that result back to cents cannot fit in decimal64 and returns NaN.

A fixed-scale abstraction therefore needs bounds checks and explicit
quantization, including checks for invalid results. A library can enforce
that contract. Widening before arithmetic can provide headroom; it does not
remove the need to establish bounds.

### Arbitrary precision

Fixed-size types are the point: stack allocation, register passing,
predictable cost, map keys, no indirection.
Third-party arbitrary-precision decimals (`shopspring/decimal`,
`cockroachdb/apd`, `ericlagergren/decimal`) serve different needs
and keep their place, as `math/big` does beside `int64`.
A decimal *struct in the standard library*
([#81886](https://go.dev/issue/81886), [#82668](https://go.dev/issue/82668))
is a different matter: see
[The decision is one-way](#the-decision-is-one-way).
Interoperation is a conversion through the canonical string,
or through `(coefficient, exponent)` pairs that the libraries already
expose and `decimal.Decompose` and `decimal.Compose` provide.

### Rounding modes as state

IEEE 754's directed rounding modes are provided as functions in
`math/decimal` (design decision 4), never as a per-goroutine or global
mode. Go has no floating-point environment and should not acquire one
for decimals.

### `decimal32`

This proposal supplies no workload case for a third width. Seven significant
digits leave less headroom for prices, quantities and rates.
It is left out and can be added later without disturbing anything here.

## Examples

These examples can be run on the
[live playground](https://marcelocantos.github.io/go-decimal-proposal/),
which compiles and runs them in your browser with no server involved.
The first visit downloads the compiler, linker and package archives,
including the embedded SQLite driver: 30.8 MB compressed.
The default example then compiles, links and runs in about 0.4 s,
and about 0.12 s on later runs
(Chromium on an Apple M4 Max, measured 2026-11-08;
[details](playground/README.md#measurements)).
The SQL example uses an in-memory SQLite database and `TEXT` columns to
demonstrate exact decimal round trips, a positive quantum included.
It does not provide SQL decimal arithmetic.
The invoice example below uses helpers in the current fork. It demonstrates
a stated rounding policy on bounded inputs, not a general ledger implementation.
The design document's [loan-schedule example](design/19787-decimal.md#an-example)
sets the built-in types beside shopspring/decimal and #82668's `math/decimal`
on one algorithm; [`research/loan`](research/loan/README.md) runs all three.

### The 0.1 + 0.2 problem

```go
a, b := 0.1, 0.2
fmt.Println("Binary: ", a+b)   // 0.30000000000000004

da, db := decimal64(0.1), decimal64(0.2)
fmt.Println("Decimal:", da+db) // 0.3
```

### Invoice calculation

This example assumes USD, nonnegative prices with at most two decimal
places and prices and integral quantities no greater than 1,000,000.
At most 1,000 lines are accepted. Decimal128 gives enough coefficient
headroom for the exact products, sum and multiplication by the stated rate.
Tax is rounded once on the subtotal to cents, with ties to even. Other tax
policies require different code.

```go
type LineItem struct {
    Description string
    Price       decimal128
    Quantity    decimal128
}
items := []LineItem{
    {"Widget A", 19.99, 3},
    {"Widget B", 4.50, 12},
    {"Shipping", 7.95, 1},
}
const maxLines = 1000
const maxPrice decimal128 = 1000000
const maxQuantity decimal128 = 1000000
cent := decimal128(0.01)
if len(items) > maxLines {
    panic("too many invoice lines")
}
var subtotal decimal128
for _, item := range items {
    // Negated comparisons reject NaN as well as out-of-range values.
    if !(item.Price >= 0 && item.Price <= maxPrice) ||
        !(item.Quantity >= 0 && item.Quantity <= maxQuantity) ||
        item.Price != decimal.Quantize(item.Price, cent, decimal.RoundTiesToEven) ||
        item.Quantity != decimal.Trunc(item.Quantity) {
        panic("invalid invoice line")
    }
    subtotal += item.Price * item.Quantity
}
taxRate := decimal128(0.0825)
tax := decimal.Quantize(subtotal*taxRate, cent, decimal.RoundTiesToEven)
total := decimal.Quantize(subtotal+tax, cent, decimal.RoundTiesToEven)
if decimal.IsNaN(tax) || decimal.IsInf(tax, 0) ||
    decimal.IsNaN(total) || decimal.IsInf(total, 0) {
    panic("invoice result is not finite")
}
fmt.Printf("Subtotal: $%6.2f\n", subtotal) // $121.92
fmt.Printf("Tax:      $%6.2f\n", tax)      // $ 10.06
fmt.Printf("Total:    $%6.2f\n", total)    // $131.98
```

Here `tax` and `total` themselves have cent quantum; `%.2f` only controls
presentation. Ordinary numeric literals remove constructors, but bounds,
rounding policy and validation remain necessary. A library implementation
can enforce the same policy.

### Currency conversion

```go
usdToEur := decimal64(0.92)
usdToGbp := decimal64(0.79)
amount := decimal64(1000.00)

fmt.Printf("$%.2f = €%.2f\n", amount, amount*usdToEur) // €920.00
fmt.Printf("$%.2f = £%.2f\n", amount, amount*usdToGbp) // £790.00
```

### Quantum preservation

```go
price := decimal64(29.90)
qty := decimal64(3)
result := price * qty

fmt.Printf("Price:  %v\n", price)  // 29.90
fmt.Printf("Qty:    %v\n", qty)    // 3
fmt.Printf("Total:  %v\n", result) // 89.70
```

Multiplication adds the quanta of the operands:
`29.90` (2 decimal places) times `3` (0 decimal places)
produces `89.70` (2 decimal places),
without any explicit rounding or formatting.

## Rationale

### Why built-in types and not a library?

See [Why a library is inadequate](#why-a-library-is-inadequate).
In short: a library decimal is excluded from `==`, `cmp.Ordered`,
constants and operators by the language's definition of them,
the exclusion lands on the code that handles money,
`complex128` set the bar and decimal clears it,
and a decimal struct in the standard library would very likely
foreclose built-in types for good.

### Native decimal hardware

Go already supports `s390x` and `ppc64le`.
IBM Z has had decimal floating point since the z9, in microcode at first,
and POWER has had a hardware unit since POWER6.
IBM Z is a mainstay of banking, often running COBOL doing decimal arithmetic.
Go can run on those machines today, and it can't reach their decimal units.

A third-party library can't close that gap.
It can wrap each operation in an assembly function,
but its values still cross a function call in general-purpose registers.
A fixed-width type in the standard library could instead
have its methods made compiler intrinsics, as the `math/bits` functions are.
A built-in type gets what `float64` gets without a second mechanism:
one instruction per operator, with its operands in floating-point registers.
The hardware also works on fixed-width IEEE values,
so an arbitrary-precision library such as #82668 can't use it at all.

This means giving up one bit layout across targets.
That layout was only ever an assumption, and it costs nothing a program may rely on:

- **Values are the same.** BID and DPD are both IEEE 754-2019 encodings
  of the same values, signs and quanta,
  so arithmetic, comparison, hashing and formatting can't tell them apart.
- **Interchange is explicit.** `math/decimal` provides both BID and DPD codecs.
  `encoding/binary` and `gob` retain their specified BID wire encoding on every target.
- **Memory never was uniform.** Byte order already differs between targets,
  and [design decision 9](#design-decisions) means memory isn't a plain IEEE encoding anywhere.
  Code reading decimals through `unsafe` was never portable.
- **Constants are the compiler's.** It encodes them for the target,
  so cross-compiling works.

The costs are these:

- **Explicit encoding conversion.** Some non-canonical patterns have no
  bit-for-bit counterpart in the other encoding. A codec crossing BID and DPD
  interprets those patterns as their IEEE values and returns canonical encoding.
- **Conversion cost.** Explicit interchange codecs and wire formats convert
  between encodings when their requested encoding differs from the native one.
- **Code.** Those targets need decimal operations in the compiler's SSA,
  and conversions at the boundary for what the hardware lacks, such as parsing,
  formatting, conversion to unsigned integers and to and from `float64`.
- **Verification.** Hardware results must match the kernel's in value, quantum
  and rounding, which the existing oracle can check on real hardware.

On `ppc64le` this is implemented, and CI runs it under QEMU on every change.
Arithmetic and comparisons compile to single decimal instructions
(`DADD`, `DSUB`, `DMUL`, `DDIV`, `DCMPU` and their `decimal128` forms),
and `decimal64` values stay in floating-point registers across an expression.
Under QEMU's POWER9 model the hardware path passes the oracle,
the conformance suite and all three published suites,
and matches the software kernel bit for bit at 10^6 cases per operator.
QEMU emulates decimal instructions with decNumber,
so this verifies the lowering and encodings, not the silicon,
and nothing has been measured on hardware yet.
`s390x` is not implemented, because QEMU doesn't emulate its decimal instructions
and no IBM Z hardware has been available.

### Why not arbitrary precision?

Fixed-size types:

1. Have no separately allocated coefficient; escaping values may still allocate.
2. Can be register-allocated by the compiler.
3. Have predictable performance.
4. Can be used as map keys.
5. Can be stored in arrays and slices without indirection.

Arbitrary precision decimal types (like `shopspring/decimal`
or `java.math.BigDecimal`) serve different use cases
and can continue to exist as libraries.

### Why not wait for operator overloading?

Operator overloading has been discussed since Go's creation
and shows no signs of being accepted.
It would also not close the gap:
overloaded operators give a library type arithmetic,
but not `==` across a cohort, not `cmp.Ordered`,
and not participation in the constant system.
A standard numeric type is still a built-in type.

### Comparison with complex types

Go already has `complex64` and `complex128` as built-in types,
a numeric kind with operators, constants and conversions
for a user base far smaller than decimal's.
They set the bar for adding a numeric kind to the language,
and [Why a library is inadequate](#why-a-library-is-inadequate)
measures decimal against it.

The precedent shows how a numeric kind fits the language,
not that adding one is cheap or would be done again.
Complex numbers were in Go from the start.
Alan Donovan [wrote on #19787](https://github.com/golang/go/issues/19787#issuecomment-6634121640)
that "I think it is unlikely we would add them today",
since outside scientific programming they are
"just another annoying case that every library must handle
in a switch over reflect.Kind",
and that it "might still be better for the minority that cares about decimals
to pay that cost (by using a library) to save the majority
from having to deal with it".
The decimal types add two such cases;
[Compatibility](#compatibility) measures what they cost.

## Compatibility

The design preserves existing source behavior.
The fork appends its new kind constants, so no existing value changes,
and it implements both proposed gates.

**Predeclared identifiers.**
The new type names `decimal64` and `decimal128`
will be added as predeclared identifiers,
not as keywords.
Like all predeclared names in Go,
they can be shadowed by user-defined identifiers,
so any existing code that happens to use these names
will continue to compile and behave as before,
just as existing code can define a variable named `int` or `string`.
Access to the new types will be gated by the `go` directive in `go.mod`,
following the precedent set by `any` and `comparable` in Go 1.18.
The fork implements the gate: with `go 1.22` in `go.mod`,
`var x decimal64` fails with
"predeclared decimal64 requires go1.28 or later".

**Type system.**
The new types participate in Go's existing type system
with no changes to the rules for type identity,
assignability, or type inference.
The `Ordered` constraint in `cmp` gains two new types,
as its documentation reserves the right to do.
That can stop existing generic code compiling:
a function constrained by `cmp.Ordered` that instantiates another
whose constraint lists today's ordered types
fails with "T does not satisfy" once the decimal types are visible,
whatever the module's `go` version
(see [Compatibility](design/19787-decimal.md#compatibility) in the design document).

**`reflect.Kind`.**
This proposal adds two new `reflect.Kind` values,
`Decimal64` and `Decimal128`, appended after `UnsafePointer`
so that no existing `Kind` value changes.
The fork does this.
No new Kind value has been added since Go 1.0,
so this is unprecedented,
but the Go team has explicitly acknowledged
that Kind growth is a legitimate future event
(see [#38831](https://go.dev/issue/38831),
where Rob Pike [wrote](https://github.com/golang/go/issues/38831#issuecomment-635008873) that
"Code that depends on Kind is likely to have to change
if any Kinds are added").

A `default` case may reject a new `reflect.Kind` safely, but its presence
does not establish correct decimal handling.
Code that uses `reflect.Kind` values as array indices
(e.g., `[reflect.UnsafePointer + 1]T`)
or that exhaustively matches all known kinds without a `default`
may panic or silently mishandle decimal values at runtime.
This is a soft compatibility concern, not a compilation break.

The cost has been measured.
A [survey](research/reflect-survey/README.md) ran 27 widely imported
reflection-based packages against the fork's types, 74 entry points each,
and CI reruns it to keep its table current.
For `decimal128`, the worst outcome per entry point was
18 correct, 35 clean errors (such as `unsupported type: decimal128`),
13 panics and 8 silent mishandlings.
Two of the panics are mongo-driver's: it deliberately panics at start-up
if `reflect` has a kind it doesn't know, whether or not the program uses one.
The fixes range from one added case in a `Kind` switch
(go-cmp, kr/pretty, gorm, testify)
to a new encoder and decoder (goccy/go-json, json-iterator, segmentio, cbor, msgpack)
and number-preserving conversion (sigs.k8s.io/yaml).
The same matrix with `shopspring/decimal`, whose `encoding` and `database/sql`
methods make it work in the JSON, YAML, TOML and SQL libraries,
gave 22 entry points correct, 16 correct in value but with the quantum lost,
10 silent mishandlings and 6 panics.
Two of those panics are mongo-driver's start-up check again,
which the fork's new kinds trigger and stock Go does not.
A library type pays less of this cost, but not none,
because many reflection libraries don't consult those interfaces.

The built-in's share falls on library maintainers, once per library,
and Go has rolled out changes of that shape before.
`go/types` began producing `Alias` nodes behind `gotypesalias`,
off by default in Go 1.22 and on by default in Go 1.23;
per-iteration loop variables were `GOEXPERIMENT=loopvar` in Go 1.21
and the default for `go 1.22` modules;
range-over-func was `GOEXPERIMENT=rangefunc` in Go 1.22
and standard in Go 1.23.
The proposed `GOEXPERIMENT=decimal` rollout follows them:
at least one release behind the flag before default-on.
Decimal is opt-in through `GOEXPERIMENT=decimal` at build time.
While it is off, the new public declarations are excluded,
`reflect` names the reserved kind numbers as `"kind27"` and `"kind28"`, and
`go/types` retains its original `IsNumeric`, `IsOrdered`, `IsConstType`,
`Universe` and `Typ` surface. Ordinary declarations named `decimal64` or
`decimal128` continue to work. Standard-library implementation access remains
private. CI checks the released API baseline, compiles consumers against both
surfaces, and runs the standard library with the experiment off.
This closes the startup kind-name failure observed in mongo-driver;
it does not establish compatibility for every third-party tool.
Library authors then have at least a release, and the survey's list of fixes,
before the new values appear in default builds.

**`go/types.BasicKind`.**
Similarly, `go/types` gains two new `BasicKind` values,
likewise appended so that `String`, `UnsafePointer` and the untyped
kinds keep their values.
This affects tools that use `go/types` for static analysis.
Tools must test their handling of new kinds; a `default` case is not
a compatibility guarantee.
The `BasicInfo` masks change value too:
with the experiment on, `IsNumeric`, `IsOrdered` and `IsConstType`
include the new flag `IsDecimal`, so `IsNumeric` is 154 rather than 26.

**Export data.**
The fork's export data moves from version 5 to version 6 of
`internal/pkgbits`, with the experiment off as well as on,
because each floating-point constant is followed by its quantum.
Tools that read export data with their own copy of the reader,
such as `golang.org/x/tools`, need the new version,
as for any change to the format.

**`encoding/gob`.**
The `encoding/gob` wire format was explicitly designed
for expansion: it has reserved type IDs
and a `firstUserId` gap that accommodates new built-in types
without breaking existing encoded streams.
A stream that carries a decimal cannot be read by a decoder built with
an older Go, even into a struct without the field
(Go 1.27 reports `gob: bad data: undefined type`),
so a service that sends decimals by gob must upgrade its readers first.

## Implementation

A working implementation exists
as a fork of the Go compiler and standard library
at [marcelocantos/go (decimal branch)](https://github.com/marcelocantos/go/tree/decimal).
A [live playground](https://marcelocantos.github.io/go-decimal-proposal/)
compiles and runs it in the browser, with no server involved.
The playground bundle is built from the revision in
[`toolchain.lock`](toolchain.lock), d6ca40c174: the UBD `decimal128` kernel,
one 128-bit kernel on every target, and the tuned `decimal64` operators (see
[Performance](#performance)), text, parsing, formats and `min`/`max` that
follow the float precedent, with no hexadecimal output, explicit BID and DPD
codecs, the square root, powers, exponential and logarithms of
`math/decimal`, its fixed-scale operations (`QuoQuantize`, `Decompose`,
`Compose` and the `RoundAwayFromZero` direction), IEEE 754-2019's total order, class and
predicates (`TotalOrder`, `TotalCompare`, `Class`, `IsCanonical`, `IsSignaling` and the rest),
the conditionally compiled public API, constant quotients that keep
IEEE 754's preferred quantum, IEEE 754-2019's names for the rounding
directions, with `Round05Up` and a direction at every `Quantize`, and the fix
for decimal128 fields in larger structs returned in registers.
Decimal is opt-in with `GOEXPERIMENT=decimal`. The playground's
checkbox is checked initially; unchecking it selects the compiler flag and
standard-library API for experiment-off builds without changing the program.
The page's footer identifies the revision running in that deployment.

The prototype changes the kernel, compiler, runtime and standard library.
Against its upstream merge base, 5be815fece, it changes 448 files,
adding 36,799 lines outside tests and 55,276 lines of tests
(`git diff --numstat`, with `_test.go` files, `testdata` directories
and the top-level `test` directory counted as tests).
At the pinned revision, d6ca40c174, `all.bash` passes on darwin/arm64 with
decimal off and with it on, which includes the API checks for both surfaces.
The decimal suites also pass under POWER emulation, and the browser
playground journey passes.
POWER emulation does not establish behaviour or performance on real hardware.

This repository's CI builds the fork with `make.bash` on linux/amd64
and there runs the kernel's tests including the long oracle run,
the end-to-end quantum checks in [`tests/quantum_validate.go`](tests/quantum_validate.go),
and the decimal tests of `strconv`, `fmt` and `math`.
It also runs the kernel's tests under `GOARCH=386`,
the tests of the kernel, `strconv`, `fmt` and `math` under js/wasm,
and the playground's examples in a headless browser.
At the pin, `go build std` succeeds with the experiment on and off
for linux/386, linux/arm, linux/amd64, linux/ppc64le, linux/riscv64,
linux/s390x, windows/amd64, windows/arm64, js/wasm and wasip1/wasm.
`all.bash` has not been run on another platform, and Windows execution
remains unverified. The kernel probe executes decimal64 kernel and language
paths at the pin on emulated linux/386 and linux/s390x; see
[Kernel probe](#kernel-probe).
That is not full language, ABI or standard-library coverage on those ports.

### Implementation status

The first implementation, called the strawman in the audit,
was audited on 2026-10-27
([full report](docs/audits/deep-dive-2026-10-27.md)).
The audit found its integration sound and its arithmetic wrong.
The arithmetic was then replaced.

Sound, verified by the audit:
the type system, SSA lowering and ABI
(values pass correctly through calls, closures, channels, `defer`,
interfaces, type switches, generics, struct and array embedding);
comparison and equality including NaN, signed zero and cross-quantum
operands; map-key hashing and equality; special-value handling
(division by zero, `0/0`, `Inf - Inf`, `0 * Inf`, `x - x`);
`encoding/gob` compatibility with streams from stock Go,
rechecked against go1.27.3 in both directions.

Fixed since the audit:

- **Constant model.** Constants carry a quantum through arithmetic,
  named constants and package boundaries,
  and typed decimal constant expressions fold as at run time
  ([Design decisions](#design-decisions) item 1).
- **Arithmetic kernel.** Rewritten as `internal/bid`, one package
  on bit patterns, with both widths generated from one template;
  `decimal128`'s arithmetic has since been replaced by the UBD kernel.
  Every operation computes an exact intermediate
  and reaches the encoding through one rounding function.
  The audit's reproducers now give IEEE results:
  `1 / 70000000000000` is `1.428571428571429e-14` in decimal64,
  and `1e20 + 1e-20` has the value `1e20` in decimal128.
  See [Testing](#testing) for the evidence, and the
  [kernel review](docs/audits/kernel-review-2026-10-31.md):
  at b7cc5d04b8, before the runtime moved onto the kernel,
  two independent AI reviewers found no wrong value, no wrong flag
  and no reachable panic, and ten faults in contract text and comments,
  which were fixed.
  Both quoted IEEE clause numbers from memory,
  because the standard's text was not available to them.
- **Conversions.** A non-constant `float64` converts from its exact
  binary value, and `decimal128(f)` for `f := 0.1` is
  `0.1000000000000000055511151231257827`.
- **Rune and hexadecimal literals.** `'a'` assigned to a decimal is `97`
  and `0x1p-2` is `0.25`.
- **Map keys.** `map[struct{A decimal64; B int}]int` and
  `map[[2]decimal128]int` compile and treat cohort members as one key.
- **32-bit targets.** `std` builds, as stated above.
- **`reflect.Value.Call`.** `decimal128` arguments and results round-trip.
- **`strconv`.** `ParseDecimal` returns `ErrRange`
  on overflow, round excess digits to nearest even,
  and reject `NaNxyz`. It accepts what `ParseFloat` accepts, underscores
  and hexadecimal included, and `FormatDecimal` checks its format byte and
  bitSize as `FormatFloat` does.
- **`reflect.Value.IsZero`, `omitempty` and templates.** Numeric,
  so a zero with any exponent is zero.

Still wrong or missing, to be fixed before any CL series:

- **Debuggers.** GDB shows decimal values correctly when Go's printer
  script is loaded. Without it, and in GDB expression arithmetic or assignment,
  GDB decodes the stored form as plain IEEE and shows wrong values (item 9).
  Delve has no decimal support. ppc64le has not been checked in a live GDB session.
- **Performance.** linux/amd64 figures come from hosted CI runners, whose
  hardware varies from run to run; see [Performance](#performance).

The changes are distributed as follows:

### Compiler (`cmd/compile`)

- **Types**: `decimal64` and `decimal128` added
  to the compiler's type system
  (`cmd/compile/internal/types`),
  type checker (`cmd/compile/internal/types2`, `go/types`),
  and IR (`cmd/compile/internal/ir`).

- **SSA**: `ssagen` lowers the decimal operators and conversions in one
  of four ways. The general one is a call to a runtime function on bit
  patterns, as `softfloat64.go` does: `decimal64` is passed as a `uint64`,
  and `decimal128` as two `uint64` halves, high first. On arm64 and amd64
  the common cases are inline integer code, written in SSA by `ssagen`:
  `decimal128` `+`, `-` and `*` on word-sized coefficients, the
  comparisons at both widths, and quantizing and integral rounding; what
  those paths refuse goes to `internal/bid` directly for `decimal128`,
  with no runtime function between, and `decimal128` division always
  does. `decimal64` `+`, `-` and `*` have the same inline paths on arm64
  and amd64, and call the kernel directly for the rest. On `linux/ppc64le` the operators become POWER decimal
  instructions (see [design decision 10](#design-decisions)).
  The remaining SSA opcodes cover constants, negation
  and the parts of a `decimal128`.
  A `softdecimal` pass removes the decimal types from what remains,
  and `decimal64` is decomposed into two halves on 32-bit targets.

- **Static data**: Decimal constants are rounded and encoded by the kernel,
  through one helper, `ir.DecimalConst`,
  used for both static data and SSA constants.
  The quantum comes from the constant's quantum attribute.

- **Conversions**: All numeric-to-decimal and decimal-to-numeric
  conversions are implemented, and call the kernel.

### Runtime (`runtime`)

- **Arithmetic**: One-line wrappers over `internal/bid`
  for decimal64 and decimal128 addition, subtraction,
  multiplication, division, comparison, min and max.
  These are called by the compiler-generated code where it has no
  inline path or direct call of its own (see SSA above).
  The runtime holds no decimal arithmetic of its own,
  and `internal/bid` is compiled in runtime mode,
  so it is safe under `-race`, `-msan` and `-asan`.

- **Hashing**: Decimal map keys hash the kernel's canonical key,
  so that `1.0` and `1.00` hash identically.

- **Equality**: Decimal map key equality uses numeric comparison
  (not bitwise), consistent with the `==` operator.

- **Printing**: The `print` and `println` builtins write the same text as
  `%v`, which keeps the quantum (`1.50`, `1e+03`, `+Inf`).

### Standard library

`internal/bid` is the one kernel.
`decimal64`'s arithmetic is generated from width-generic templates and works
on BID; `decimal128`'s is the UBD kernel, written by Michael Howard,
behind which the BID entry points are conversions.
The runtime, `strconv`, `math/decimal`, `testing/quick`
and the compiler's constant encoding and fast paths go through it directly,
and `hash/maphash` through the runtime's hasher.
The other packages use the public API
of the new types (operators, `reflect`, `strconv`).
`TestNoBIDStrawman` in `internal/bid` parses every non-test Go file
under `src` and `test` and fails on BID encoding logic
outside the kernel, with eight files allowlisted, each for a stated reason.
It runs in `all.bash`.

### Bootstrap

The minimum bootstrap toolchain is upstream's, go1.26.0,
and this repository's CI bootstraps with go1.26.
`internal/bid` operates on bit patterns and has no decimal-typed signatures,
so the bootstrap compiler can compile it,
and it is in the list of packages `cmd/dist` copies for the compiler.
The implementation uses `//go:build !compiler_bootstrap` tags
on `internal/bid/float.go` and `cmp`'s `ordered.go` and `ordered_nodecimal.go`
to ensure that the bootstrap compiler
(which does not know about decimal types)
can still build the new compiler.
Packages that are only compiled by the new compiler
(e.g., `reflect`, `fmt`) do not need build tags.

### Testing

Each of these ran green at the commit above.

- **Oracle.** `TestKernel` compares the kernel with an exact reference model
  in `internal/bid`'s external tests, built on `math/big`.
  It reports no mismatch at 10^6 cases per operation and width,
  in three operand regimes.
  It runs at that size in this repository's CI on linux/amd64,
  and at 10^5 in the package's ordinary test run.
- **Conformance suite.** `TestConformance` runs 4,723 vectors over
  101 operations in `internal/bid/testdata`.
  4,535 of them were written from the package contract and the standard
  without reading the kernel or the oracle;
  the 183 added with `QuoQuantize` and the round-up direction
  were written alongside the kernel change,
  with expected results computed in exact rational arithmetic outside Go,
  and the 5 added with `Round05Up` take their results from Python's
  `decimal` module.
  All pass against the kernel, and `TestConformanceReference` holds
  the oracle to the same vectors.
  It runs in `all.bash`, and in CI on linux/amd64, 386 and js/wasm.
- **Worked examples.** `TestContractExamples` checks each
  example in the package documentation against both the kernel and the oracle.
- **Published vectors.** Three independent published suites
  are a local check and stay out of the tree:
  Cowlishaw's decTest, Intel's `readtest.in` and IBM Haifa's FPgen 1.02.
  `TestNoPublishedVectors` enforces that.
  The kernel and `math/decimal`'s functions pass 24,808 decTest vectors,
  60,060 Intel vectors and 34,668 FPgen vectors with no failures:
  119,536 in all, at the pin.
  The 260 decTest vectors that round away from zero (decTest's `up`)
  were skipped until `RoundAwayFromZero` existed, and the 184 that
  round-05up (decTest's `05up`) until `Round05Up` did. The square root, the powers, the exponential and the
  logarithms account for 3,113 of them; before `math/decimal` had those
  functions their vectors were skipped.
  Another 202,495 are skipped, each with a named reason,
  such as other formats, rounding modes the functions don't take,
  non-IEEE operations, FPgen vectors
  that take a trap the contract doesn't have, and named divergences
  (GDA's `power(0, 0)` is a NaN where IEEE 754-2019's is 1, for one).
  The runner is one file that will be deleted before a CL series.
- **Allocation.** `TestAllocs` asserts that every exported function of the
  kernel, at both widths and in seven rounding directions,
  allocates nothing on operands that reach the slow paths.
- **Through the language.** `test/decimal.go`, `test/decimal_const.go`,
  `test/decimal_const_overflow.go`, `test/decimal_map.go` and
  `test/decimal_print.go` cover operators, rounding, quantum through
  inexact arithmetic, overflow ties, subnormals, constants, map keys and
  printing.
  The audit's oracle in [`tests/oracle`](tests/oracle),
  run through the language's operators, reports no mismatch
  at 10^5 cases per operation and width.
  It is run by hand.
  Its two reproducers are also compared in the playground's browser journey.
- **Standard library.** Tests in each modified package.

Not yet covered: complete language and ABI coverage on 32-bit and big-endian
ports, Windows execution and `all.bash` beyond darwin/arm64. The kernel probe below adds bounded port evidence.

### Kernel probe

[`research/kernel-probe`](research/kernel-probe/README.md) is a differential
test of decimal64 against Python's `decimal` module, written on 3 November
2026 by a GPT-6 Astra session asked to red-team the proposal. It chose its
cases from the IEEE 754-2019 decimal64 rules rather than the repository's
suites, and encodes operands and decodes results with its own formulas.
"Independent" means a different model from the one that wrote the kernel;
no person wrote or reviewed it.

At the pin, d6ca40c174, it runs 134,770 cases per target (add, subtract,
multiply, divide and quantize in all seven rounding directions, parsing with
its status, and text round trips), 41,360 of them also through the operators
or `Quantize`; `Round05Up` is checked against Python's `ROUND_05UP`. It finds no discrepancy natively on darwin/arm64 or under
Docker's emulation on linux/386 and big-endian linux/s390x. At its first run,
at fork commit 3395b13718, it found none in 97,130 cases per target.

It supports the tested decimal64 operations and finite round trips. It does
not establish complete IEEE conformance, decimal128 arithmetic coverage,
noncanonical encoding coverage, every conversion or formatting mode, full
ABI and codec coverage, physical IBM hardware behaviour or performance.

### Performance

There is no hand-written assembly. The software kernel is Go; on arm64 and
amd64 the compiler generates inline integer code for the common cases of the
operators, comparisons and rounding, and on `linux/ppc64le` the operators
compile to POWER decimal instructions instead. The kernel was profiled and
tuned in November 2026 (fork branch
[`perf/t13-final`](https://github.com/marcelocantos/go/tree/perf/t13-final),
measured at commit 6e1004c73a, on top of the Codex performance branch).
The branch was squashed into the fork's `decimal` branch as 8d70355b35;
its commits after the measured one change tests, documentation, the
benchmark baselines, text output (println, `%v` and `strconv` now follow
Go's float layout) and no arithmetic. (The squash also made the `math` bits
functions return IEEE BID and removed the BID and DPD codecs, by mistake;
the current pin restores both.) The pin e5db2abe94 added three things on top.
Division of one 34-digit value by another does its two quotient steps
inline and selects between each step's two candidate remainders: 76.5
cycles to 70.1 on a repeated pair and 90.8 to about 83 on random operands.
A coefficient of nine digits or more is formatted in place, eight digits
at a time, as a money amount already was: formatting 34 digits fell from
665 instructions and 80 cycles to 393 and 47. And a second survey, of
every row of the kernel's benchmark and of every operation on operands
drawn at random, found paths the first had passed over:

- the remainder of two amounts, which had no fast path, is one division
  instruction (48 cycles to 9.6), and the remainder of operands far apart
  is a third faster;
- converting a 34-digit value to `float64` no longer sends about one
  random value in a few hundred to an exact multiprecision path: 19 ns on
  average at ordinary exponents and 201 ns at an exponent of 270, where
  the benchmark's one fixed value read 10 ns, are 12 ns at every exponent;
- the fused multiply-add of 34-digit operands has a straight path, as
  division, addition and multiplication have: 101.6 cycles to 47.7 on
  random operands;
- adding word-sized operands far apart, and a zero dividend or divisor,
  are decided without the general routine (26.7 cycles to 15.9; 18.2 to
  6.8);
- quantizing a 34-digit value, which is how a division's result is
  brought to two places, has a straight path (33.8 cycles to 19.4), and a
  comparison of values whose exponents are near takes half the products
  (16.8 cycles to 14.6);
- the functions of `math/decimal` inline into their callers, where
  `decimal.Abs` had been four calls around one instruction (9.1 cycles to
  3.1).

The pin 43fbd4bf6d added three more. Formatting converts eight
digits by two lookups in a table of four-digit entries, not four in a
table of pairs: 34 digits went from 393 instructions and 47.6 cycles to 344
and 37.2 (16% faster on an AMD EPYC 7763), and an eleven-digit amount from
30.0 cycles to 26.5. The remainder's modular product, beyond the first
stride of the exponent gap, divides by one 128-bit step with a precomputed
reciprocal (the remainder at the widest gap, 137 ns to 121). And the sign
and class functions of `math/decimal` read and write the stored word's sign
and class bits directly (`decimal.Abs` 3.0 cycles to 0.9, `decimal.IsNaN`
4.0 to 1.6, both measured in one session).

The three pins before the current one, 61de57f7d1, 26bb881500 and
a403f0b413, change no arithmetic and no kernel code, so the kernel
figures below, measured at 43fbd4bf6d, stand. a403f0b413 restored the stored-bits functions and
the codecs, and added twelve functions to `math/decimal`: `Sqrt`,
`ScaleB`, `LogB`, `NextUp`, `NextDown` (since renamed `Ldexp`, `Logb` and
`Nextafter`, as `math` names them), `Pown`, `Compound`, `Rootn`,
`Pow`, `Exp`, `Log` and `Log10`. They are correctly rounded. 26bb881500
tunes them once, stops them allocating, and fixes a panic on powers far
out of range; 61de57f7d1 tunes the integer powers again; see
[Functions beyond arithmetic](#functions-beyond-arithmetic).

The pin 8dd921da41 gives `decimal64` what `decimal128` had. On
arm64 and amd64 the compiler computes the common cases of `+`, `-` and `*`
inline, and calls the kernel directly for the rest; in the kernel,
addition, multiplication and division have straight paths in front of the
general routines. On money amounts `+` takes 0.55 ns against `float64`'s
0.44 and `*` 1.07, and a division 4.3 ns where it took 7.1 (measured at
74c1d3126f; the pin adds only a test's expectations; at d6ca40c174 they
read 0.57 against 0.46, 1.11 and 4.43); see
[`decimal64` beside `float64`](docs/performance.md#decimal64-beside-float64).
No `decimal128` code changed; three rows of the kernel benchmark, two
conversions from binary floating point to `decimal128` and the formatting
of a `decimal64`, moved 4 to 12% with code placement alone.

The pin 6262f481d3 made the decimal types follow the float
precedent wherever nothing about decimals calls for a difference (see
[Design decisions](#design-decisions)). Arithmetic is unchanged.
`min` and `max` of members of one cohort take about 2.5 ns more, to order
them by totalOrder. `strconv`'s `FormatDecimal`, `AppendDecimal` and
`ParseDecimal` at bitSize 64 take about 3 ns more, to check and narrow
their arguments as `FormatFloat` and `ParseFloat` do; `fmt` is unchanged.
The new `'x'` format takes 90 to 185 ns at precision −1 and 30 to 60 ns at
explicit precisions on ordinary values. The previous pin, ccc8ddcdac, moved
the stored-bits functions from `math` to `math/decimal` and changed no
implementation. The pin 5032fd7754 added `QuoQuantize`, `Decompose`,
`Compose` and the round-up rounding direction, now `RoundAwayFromZero`, to
`math/decimal`.
`QuoQuantize` takes about 7 ns for `decimal64` and 12 ns for `decimal128` on
darwin/arm64; the existing rows were not re-measured.
The current pin, d6ca40c174, replaces `decimal128`'s arithmetic with the UBD
kernel (marcelocantos/go#1, #7 and #8), makes compact inline code the default
for both types (`-d=decimalinline=2`), adds IEEE 754-2019's total order, class
and predicates, removes hexadecimal output and the `Native` bits functions,
retakes the linux/amd64 benchmark baseline, keeps the preferred quantum
for constant quotients with no finite decimal expansion, which changes no
run-time code, renames the rounding directions and adds `Round05Up`, adds
`IsSignaling`, and specifies that decimal operations are never fused, which
the compiler already did not do. The tables below were remeasured at this
pin on 2026-12-04, beside the figures of the pins they replace.

Under the UBD kernel, `decimal128` through the operators is about level
with the BID kernel on fixed operands (faster on 11 of the comparison's 20
rows, slower on 8, among them parsing and formatting) and slower on several
rows of operands drawn at random: comparing two amounts drawn at random rose
from 2.5 to 7.1 ns, adding them from 4.9 to 6.4, and parsing rose by a
quarter to a third. The kernel's own `decimal128` entries, which take and
return the BID interchange encoding, are slower on almost every row (by 22%
over its rows). Each converts its operands to UBD and its result back, at
1.1 to 1.4 ns a conversion, which accounts for part of that; a program's
operators work on the stored UBD form and do not convert.

In outline:
division by powers of ten and by two-word divisors uses precomputed
reciprocals instead of hardware division; the common word-sized cases have
exact fast paths, inline in the compiler for `+`, `-`, `*` and the
comparisons; binary floats convert through a table; parsing reads eight
digits at a time and formatting writes them eight at a time; every decision
that depends on the operands' digits (the direction of a rounding, a
correction of a quotient estimate, the second half of a digit count) is
computed as a carry, a borrow or a mask and not branched on; and decimal128
division, addition and multiplication each have a hand-written entry that
computes the usual finite case in one straight pass and hands everything
else to the general routine. None of it changes a result bit: the
`math/big` oracle, the 4,502 conformance vectors and the three published
suites (then decTest 22,183, Intel 58,064, FPgen 34,668 passes, no failures)
hold at every commit, the fork agrees bit for bit with decimal128-go,
bid754, Intel's library and decQuad on 18,000 random operand pairs in seven
operations, and `all.bash` is green with the experiment on and off.

[`docs/performance.md`](docs/performance.md) is the full account: the
current figures in one place, the passes that produced them in order, what
was measured and rejected, and what was learned.

Two measurements shaped the last pass and are worth knowing when reading
any decimal benchmark, this one included.

*A benchmark that repeats its operands trains the branch predictor on
them.* A pool of four operand pairs, or of 4,096 walked in order, is
learned, and every branch on the operands' digits is then predicted; on
operands drawn in an order the predictor cannot learn, the same code can
take two to three times as long. The tables below therefore have a second
set of rows, on operands drawn at random, and those are the ones that say
what real data costs. The effect is not specific to this implementation:
the other libraries lose more on those rows than the built-in type does.

*The time of an operation was set by how many instructions it executed,
not by what it computed.* The processor's own counters showed a division
of two money amounts retiring 470 instructions at more than six to the
cycle, when its arithmetic needs under 150: the rest was the general
routine's decoding, calls to helpers too large to inline (each of which
sends every live value through memory in Go's calling convention), and a
rounding routine that begins by rediscovering what its caller knew. The
hand-written entries are the response: 505 to about 200 instructions for
that division, 353 to 207 for a 34-digit addition, 486 to 203 for a 34-digit
multiplication.

The figures below are from the kernel's benchmark on an Apple M4 Max
(macOS 26) with no other builds or benchmarks running. The first column of
each pair is the pin at the start of the work, 903d630330, as medians of 12
interleaved rounds (1-minute load 5.2 to 8.6, from the machine's resident
daemons). The second is the ratchet baseline at 43fbd4bf6d,
[`bench_baseline_darwin_arm64.txt`](https://github.com/marcelocantos/go/blob/43fbd4bf6d/src/internal/bid/testdata/bench_baseline_darwin_arm64.txt),
medians of its 8 runs (load 5.6 to 9.8), taken by its stated procedure,
with a 10% band. The third is the current pin, d6ca40c174, as medians of 8
interleaved rounds of the same binary and flags (load 3.6 to 7.8). A round
was kept only when its 41 `float64` rows were within 5% of the baseline's,
because the machine slowed some long runs in bursts; 8 of 21 were kept, and
in them the `float64` rows read 3–4% above the baseline, which is the
machine's share of every row's change. Every row includes a loop floor of
about 0.3 ns. The `decimal128` column is the kernel's BID entries, which
convert to and from UBD at the current pin (see above); the operators'
figures are under "Through the operators" and in the comparison below.

| Operation (kernel function) | decimal64 | decimal128 (BID entries) | float64 |
|---|---|---|---|
| Add | 11.4 → 5.7 → 5.0 ns | 17.1 → 6.2 → 9.7 ns | 0.94 → 0.97 ns |
| Add, exponents far apart | 11.0 → 5.5 → 5.4 ns | 20.0 → 6.3 → 9.4 ns |  |
| Multiply | 11.1 → 6.2 → 3.7 ns | 22.6 → 6.9 → 12.9 ns | 0.95 → 0.97 ns |
| Divide, 34-digit quotient | 11.4 → 8.9 → 5.1 ns | 32.6 → 18.0 → 25.1 ns | 0.92 → 0.97 ns |
| Divide, exact quotient | 12.1 → 8.3 → 5.8 ns | 31.8 → 4.0 → 7.7 ns |  |
| Fused multiply-add | 17.4 → 10.9 → 11.4 ns | 31.3 → 17.1 → 18.4 ns | 1.27 → 1.31 ns |
| Quantize | 10.3 → 4.5 → 4.9 ns | 17.3 → 5.3 → 8.1 ns |  |
| Less than | 7.4 → 4.5 → 4.5 ns | 9.2 → 5.4 → 7.1 ns | 1.01 → 1.06 ns |
| Convert from `float64`, typical | 12.3 → 8.4 → 9.3 ns | 20.8 → 11.5 → 14.0 ns |  |
| Convert from `float64`, largest value | 395 → 9.0 → 9.9 ns | 411 → 13.4 → 15.3 ns |  |
| Parse, short string | 20.3 → 4.6 → 4.9 ns | 16.3 → 5.0 → 4.8 ns | 12.7 → 13.1 ns |
| Format to a buffer | 13.4 → 9.7 → 10.0 ns | 22.6 → 9.1 → 10.9 ns | 23.7 → 23.5 ns |

Rows that the benchmark gained later, from the pin before 43fbd4bf6d,
through 43fbd4bf6d, to d6ca40c174: the remainder of two amounts about
13 → 2.9 → 5.1 ns; the remainder at the widest exponent gap 193 → 121 → 129
ns; a 34-digit `decimal128` to `float64` 10.2 → 6.7 → 7.3 ns on the fixed
value and 18.9 → 10.9 → 11.5 ns on values drawn at random. Over the 246
rows d6ca40c174 shares with the 43fbd4bf6d baseline, the geometric mean
rose 3.5% for `decimal64`, 3.4% for `float64` and 22.4% for `decimal128`;
`decimal64` multiplication and division fell by about two fifths, and the
round trip between the stored form and the BID encoding (`ToNative` and
`FromNative`) went from 0.3 ns to 1.1–1.4 ns.

Measured in one session at 6e1004c73a, over the 219 rows the two trees
share, both widths, the geometric mean fell by 31%; the changes since
lower it by a further 4% over the 244 rows shared by that session and the
previous baseline, and the current pin's changes by 0.6% more over the 252
rows of the last two baselines. (The two conversions from `float64` move by up to a tenth from one
baseline to the next with the same instructions executed, 367 for the
typical value: their compiled code is identical but for the addresses of
its tables, which the linker places differently in each build. The typical
decimal128 conversion read 13.1 ns in the previous baseline and 11.5 ns in
this one.) The largest single moves were the slow paths:
converting the largest `float64` fell from 411 ns to 13 ns, parsing a
34-digit numeral from 106 ns to 27 ns, and a decimal128 division with an
exact quotient from 32 ns to 4 ns (the quotient of two one-word
coefficients is found from their factors of two and five, without the long
division).

**Through the operators.** The compiler lowers `+`, `-`, `*` and the
comparisons on word-sized coefficients to inline integer code, so money
values never reach the kernel, and it calls the kernel's entries directly
for the rest. Measured on identical operands, the same machine and the
same conditions, at 6e1004c73a, pin → tuned: money `+` 9.1 → 0.72 ns,
`×` 9.5 → 1.44 ns, `/` 36.1 → 10.0 ns, `<` 7.3 → 1.79 ns; two 34-digit
operands `+` 27.3 → 10.2 ns, `×` 36.6 → 10.6 ns, `/` 33.7 → 22.1 ns;
operands 60 decades apart `+` 25.2 → 7.7 ns. The geometric mean of these
rows fell by 70%. At d6ca40c174, in the comparison below, whose rows for
the built-in type are these operators, they read: money `+` 0.61 ns, `×`
1.14, `/` 7.89, `<` 0.80; two 34-digit operands `+` 6.64, `×` 8.70, `/`
19.7; operands 60 decades apart `+` 4.27; and the comparison of two 34-digit
values 4.25.

**Against other implementations.** The harness in
[`research/perf-compare`](research/perf-compare/README.md) runs the fork,
[`migueldecimal128/decimal128-go`](https://github.com/migueldecimal128/decimal128-go),
[`sky1core/bid754`](https://github.com/sky1core/bid754), Intel's RDFP C
library and decNumber's decQuad (both through cgo, with their own C loop
cost measured separately), `shopspring/decimal` and `float64` on identical
operands, after checking that every IEEE candidate returns bit-identical
results (18,000 operand pairs, no mismatch). Its latest results are with
the fork at d6ca40c174 and decimal128-go at `861751b`, the head of its
`main` on 2026-11-29, every candidate interleaved over 12 rounds with no
other builds or benchmarks running (load 3.4 to 8.2, from resident
daemons; the candidates share it), each round kept only when its `float64`
rows matched the previous run's within 5%; the previous run, at
61de57f7d1 with decimal128-go at `da6575c`, is the "earlier" figure quoted
below. The fork's rows go
through the public API (the
operators, `math/decimal`, `strconv`), not the kernel directly. The C
columns are the libraries' own cost without the cgo transition (13–21 ns
per call). All figures are ns per operation.

On fixed operands, four variants of one pair, which every candidate's
branches predict:

| Operand set | built-in `decimal128` | decimal128-go | bid754 | Intel C | decQuad C |
|---|--:|--:|--:|--:|--:|
| Add, `1234.56 + 78.90` | 0.61 | 1.11 | 12.9 | 5.97 | 8.01 |
| Add, two 34-digit coefficients | 6.64 | 8.16 | 38.4 | 11.6 | 32.9 |
| Add, exponents 60 apart | 4.27 | 4.82 | 14.1 | 6.47 | 27.4 |
| Subtract, money | 0.94 | 1.63 | 14.8 | 6.19 | 20.6 |
| Subtract, two 34-digit coefficients | 7.03 | 8.01 | 42.6 | 13.1 | 42.6 |
| Multiply, money | 1.14 | 1.37 | 28.4 | 12.7 | 12.8 |
| Multiply, two 34-digit coefficients | 8.70 | 10.8 | 129 | 30.1 | 30.8 |
| Divide, money | 7.89 | 7.76 | 164 | 35.3 | 63.9 |
| Divide, two 34-digit coefficients | 19.7 | 15.4 | 155 | 32.8 | 124 |
| Divide by 1000, exact | 5.16 | 6.76 | 145 | 45.2 | 31.1 |
| Fused multiply-add, money | 4.04 | 4.15 | 66.0 | 18.2 | 24.5 |
| Fused multiply-add, 34 digits | 10.5 | 19.1 | 156 | 47.1 | 101 |
| Quantize to 0.01, money | 0.64 | 1.78 | 24.1 | 3.04 | 4.80 |
| Quantize to 0.01, 34 digits (invalid, NaN) | 2.77 | 3.05 | 16.5 | 2.91 | 5.39 |
| Less than, money | 0.80 | 5.71 | 6.53 | 2.45 | 8.73 |
| Less than, 34 digits | 4.25 | 5.41 | 11.6 | 4.09 | 10.7 |
| Parse, money | 7.93 | 18.8 | 34.9 | 9.31 | 11.1 |
| Parse, 34 digits | 20.3 | 57.0 | 86.8 | 26.5 | 19.4 |
| Format to a buffer, money | 5.87 | 14.7 | 20.5 | 5.29 | 6.05 |
| Format to a buffer, 34 digits | 10.9 | 31.8 | 60.4 | 24.8 | 6.43 |

On pools of 1,024 random operand pairs drawn in an order no predictor can
learn (every row carries about 2 ns of the generator, the same for each
candidate; the C libraries loop over the same pools inside C):

| Operands drawn at random | built-in `decimal128` | decimal128-go | bid754 | Intel C | decQuad C |
|---|--:|--:|--:|--:|--:|
| Add, amounts | 6.44 | 7.49 | 34.6 | 25.3 | 29.9 |
| Add, 34-digit values | 11.8 | 15.5 | 66.2 | 34.8 | 53.9 |
| Subtract, 34-digit values | 12.2 | 15.6 | 69.1 | 35.3 | 56.5 |
| Multiply, amounts | 2.03 | 3.70 | 41.6 | 23.6 | 33.7 |
| Multiply, 34-digit values | 13.7 | 13.5 | 158 | 49.0 | 54.7 |
| Divide, amounts | 13.2 | 16.6 | 172 | 40.9 | 79.8 |
| Divide, 34-digit values | 21.8 | 35.6 | 179 | 40.2 | 194 |
| Less than, amounts | 7.10 | 14.8 | 15.0 | 6.11 | 17.8 |
| Less than, 34-digit values | 5.91 | 15.4 | 23.4 | 9.45 | 16.2 |

The built-in type is the fastest of the five on 7 of the 9 random-operand
rows and on 14 of the 20 fixed rows. decimal128-go, whose `main` gained
42 commits between the two runs, is 34–68% faster than before on most
34-digit and division rows. It is ahead on dividing two 34-digit values
(15.4 against 19.7 ns), level on dividing two money amounts (7.76 against
7.89) and on multiplying random 34-digit values (13.5 against 13.7).
Intel's library is ahead on comparing amounts drawn at random (6.11
against 7.10), on comparing two 34-digit values (4.09 against 4.25) and on
formatting a money amount (5.29 against 5.87), where it writes
`+123456E-2` and the built-in type places the point, `1234.56`. decQuad is
ahead on parsing and formatting 34 digits (19.4 against 20.3 ns, and 6.43
against 10.9), where its densely packed decimal encoding gives it the
digits for free: each ten bits are three characters by a table, where a
binary coefficient has to be divided. Of the rows the harness measures and
this table leaves out, quantizing `1.23456789E+30` to two places, a word
scaled by 24 digits, takes 5.44 ns against Intel's 3.04 and
decimal128-go's 5.40.

Against the earlier run, the built-in type's largest moves are on
`decimal128`'s new kernel: comparing amounts drawn at random rose from 2.5
to 7.10 ns, adding them from 4.9 to 6.44, parsing a money amount from 6.0
to 7.93 and 34 digits from 16.4 to 20.3, and formatting by 11–13%;
comparing two money amounts fell from 1.72 to 0.80 and quantizing one from
0.82 to 0.64.

The next two paragraphs describe the BID kernel as it was tuned through
43fbd4bf6d, which `decimal64` still uses; `decimal128`'s arithmetic is now
the UBD kernel.

Two costs were taken knowingly. A division that is not exact pays about a
tenth for the test that finds exact quotients, which are the usual result
of dividing an amount by a count. And sums of 34-digit values at one
exponent or one apart, whose sums carry often and alternate between the
exact and the rounded case, run about a sixth slower than before the
straight paths; three branch-free variants cured that and cost every other
sum a third or more. (A third cost, the division of two 34-digit values on
a repeated pair, 8% slower when its corrections became masks, is gone: the
selection between remainders and the inline quotient steps took it from
22.1 ns to 18.9, below where it started.)

The money rows come from a small front on each exported operation
that decides word-sized operands with equal exponents in place and calls the
general path otherwise ([docs/performance.md](docs/performance.md#the-one-nanosecond-call)
records how it is kept inline). The
far-exponent row comes from a face-value rounding of the swamped addend
outside the kernel's single rounding routine, adopted as a named exception
with a proof of its input bounds, its own boundary test and an allowlist in
the test that enforces the contract. Assembly was prototyped for the wide
multiply and the reciprocal step on arm64 and rejected on measurement: an
assembly call costs more than the two instructions it saves, and
`GOAMD64=v3` already yields MULX from the Go source. What the second survey examined and left, with the measurement that
decided each, is in the kernel's documentation under "Examined and left":
formatting a money amount with strconv's dispatch split, a Montgomery
product for the remainder of operands far apart, a branch-free shift in
the conversion from binary, and a `decimal64` division with an entry of
its own. These findings are
recorded in the fork's ledger (🎯T13) and in the kernel's documentation
(`internal/bid/doc.go`: "Operands without a pattern", "Division",
"Remainder", "Straight paths", "Examined and left").

On linux/amd64 the tuned kernel, measured by the CI bench job on a hosted
runner at the fork's 1395a73231 (AMD EPYC 9V45, 4 vCPUs; the file
[`bench_baseline_linux_amd64.txt`](https://github.com/marcelocantos/go/blob/1395a73231/src/internal/bid/testdata/bench_baseline_linux_amd64.txt)
as it was then),
gives decimal128 add 7.2 ns, multiply 9.1, divide 26.4 (6.2 for an exact
quotient), FMA 23.4, quantize 6.5, less-than 7.6, parse 7.1, format 19.7,
and decimal64 add 5.0, multiply 8.4, divide 10.3, FMA 13.1; on operands
drawn at random, decimal128 add 16.7, multiply 14.7, divide 27.4 (15.8 for
money amounts) and less-than 8.9. The previous baseline, on the same CPU
model before the final pass, had divide 32.0, money division drawn at
random 173.6 and 34-digit division drawn at random 122.6.

Hosted runners vary from one VM to the next, so the final pass was also
timed against its starting point on one runner, both trees in interleaved
rounds (an EPYC 7763, a slower machine). Over the kernel's fixed rows the
two are level (geometric mean +0.3%): decimal128 multiplication fell 32%,
addition 25%, exact division 64% and far-exponent FMA 55%, while the
comparisons rose 15–20% and a few rows by more (division by zero 36%,
parsing a long numeral into decimal64 19%). The comparisons were then timed
against their earlier branching form on one EPYC 9V45: 5.0 ns against the
branch-free 7.6 when a pool of operands repeats, 14.9 against 8.8 when the
operands are drawn at random. The branch-free form is kept, as on arm64,
where it wins both (5.9 against 6.7, 7.0 against 12.7): operands that
repeat in a learnable pattern are a property of benchmarks more than of
programs, and the homogeneous case, money amounts at one quantum, is
decided in line by the compiler and never reaches the kernel.

The long form was timed the same way, the pin before it against the pin
with it on one runner (an EPYC 7763, 12 interleaved rounds): formatting
mixed decimal128 values fell from 35.6 to 29.5 ns (17%), short values from
21.1 to 16.4 (22%), mixed decimal64 values from 23.0 to 21.9 (5%), and no
formatting row rose.

The second survey's changes were timed the same way, the pin before them
against the pin with them on one runner (an Intel Xeon 6973P, 12
interleaved rounds). Over the arithmetic and conversion rows the geometric
mean fell 6%: far-exponent addition 12.2 to 9.5 ns (22%), division by zero
6.7 to 3.7 (45%), the fused multiply-add 29.9 to 24.8 (17%), the remainder
28.2 to 23.8 (16%) and at the widest gap 230 to 154 (33%), a 34-digit
value to `float64` 16.7 to 12.6 (25%); the division of two 34-digit values
was level, since amd64 divides by its instruction and not by the steps
that changed. The quantize path and the comparison of near exponents,
timed against that pin on an Intel Xeon 8573C: less-than on `decimal128`
11.3 to 10.1 ns (11%) and 11.7 to 10.3 on random operands (12%), quantize
9.2 to 8.7 (5%), no row up. The linux/amd64 baseline in the fork was retaken at the pin
on another runner (an EPYC 9V74, about 1.4 times as slow on every row as
the 9V45 above) and again on an EPYC 7763, so its figures are not
comparable with those quoted here.

The arithmetic allocates nothing:
`TestAllocs` asserts that for every exported kernel function,
and every row of the baseline reports zero allocations.
This is a property of the measured kernel, not an advantage established
over every library. Fixed-width libraries can also avoid allocation, and
#82668 proposes an integer fast path.

Application cost. Kernel timings alone do not establish it: a useful
comparison executes equivalent invoice or ledger rules through compiled
user code, including parsing, rounding, accumulation and formatting. The
UW-Madison decimal application benchmarks, as ported to Go by
migueldecimal128 (GPL; run in a separate clone, results only in
[`research/perf-compare/results/uw-madison-d6ca40c174.md`](research/perf-compare/results/uw-madison-d6ca40c174.md);
the previous run is in
[`uw-madison-fork.md`](research/perf-compare/results/uw-madison-fork.md)),
ran with an adapter over the built-in type that uses only the operators,
`math/decimal` and `strconv`, on this machine, all libraries interleaved in
one session, every correctness gate passing (75 of 75). Compute time in ns
per record, median of three sessions at d6ca40c174 (load 4.5 to 7.2), with
decimal128-go at `861751b`, the head of its `main` on 2026-11-29, and the
harness at the same commit as before, its two adapters for the fork moved
to the renamed rounding directions; the earlier figure is the previous
run, at 61de57f7d1 with decimal128-go at `da6575c` (load 12.1 to 13.5):

| Benchmark | built-in `decimal128` | decimal128-go | bid754 | built-in, before tuning |
|---|--:|--:|--:|--:|
| Euro conversion | 731 → 760 | 872 → 727 | 2,502 → 2,355 | 1,765 |
| Tax, federal | 2,025 → 1,874 | 2,576 → 2,038 | 10,538 → 9,496 | 5,419 |
| Tax, CA | 410 → 383 | 463 → 389 | 2,064 → 1,849 | 1,135 |
| Tax, NC | 651 → 613 | 781 → 633 | 3,235 → 2,990 | 1,739 |
| Banking | 594 → 601 | 872 → 741 | not supported | could not run |
| Risk management | 5,825 → 5,177 | 14,419 → 12,481 | not supported | could not run |
| Telco | 28.3 → 26.7 | 82.3 → 85.5 | not supported | 166 |

bid754 did not change between the runs and reads 6–10% faster, which is
the difference in the machine's load. decimal128-go is now 4% faster than
the built-in type on euro conversion; it takes 2–9% longer on tax, 23%
longer on banking, 2.4× as long on risk management and 3.2× on telco. The
built-in type is 3.1–5.1× faster than bid754 where bid754 runs; the tuning
made it 2.3–3.0× faster on the four benchmarks it could run before and
6.2× on telco. The last column is from an earlier session (2026-11-09). Banking and risk
management need `Compound`, `Pown`, `Pow` and `Log10`, which `math/decimal`
has had since a403f0b413 and which the two pins since made faster
(banking was 794 there and risk management 10,521; 629 and 5,979 at
26bb881500); bid754 has no power or logarithm.
Sessions differ
by several percent
with the machine's load: at 6e1004c73a on a quieter machine (load 4.0 to
4.9) the built-in type took 671, 1,873, 374, 607 and 28.4 and
decimal128-go 845, 2,368, 439, 728 and 80.3. Formatting is 40–70% of every loop, for
every library, and the adapter's conversion to the benchmark's notation
is worth 3–12% on its own: a second adapter that differs only there reads
that much slower on euro and federal tax.

### Functions beyond arithmetic

`math/decimal`'s square root, powers, roots, exponential and logarithms
are correctly rounded, and were written for that first; they have had two
tuning passes. The special cases and the exact results are decided from the
coefficients; every other result is computed in a small multiple-precision
binary arithmetic, to a precision that doubles until the result's digits
are certain, and rounded once by the kernel. That arithmetic keeps its
numbers on the stack, so a call allocates nothing unless a result needs a
third evaluation. Medians of 8 runs of `BenchmarkElementary` at d6ca40c174
on the same machine (load 3.8 to 5.2), `decimal128`, beside the medians at
61de57f7d1 (load 13 to 41), after the first pass, at 26bb881500, and
before either, at a403f0b413, where the last eight rows allocated. No row
allocates at d6ca40c174.

| Function, operands | d6ca40c174 | 61de57f7d1 | After the first pass | Before tuning |
|---|--:|--:|--:|--:|
| `Ldexp(amount, 2)`, then `ScaleB` | 7.0 ns | 8.5 ns | 8.0 ns | 7.9 ns |
| `Logb(amount)`, then `LogB` | 10.2 ns | 10.6 ns | 9.8 ns | 9.9 ns |
| `Nextafter(amount, +Inf)`, then `NextUp` | 20.6 ns | 14.6 ns | 13.8 ns | 13.7 ns |
| `Pown(x, 3)`, exact result | 21 ns | 23 ns | 22 ns | 22 ns |
| `Sqrt(x)`, exact result | 0.37 µs | 0.36 µs | 0.35 µs | 0.35 µs |
| `Pown(1 + rate, 360)` | 0.26 µs | 0.25 µs | 0.40 µs | 0.73 µs |
| `Compound(rate, 360)` | 0.26 µs | 0.26 µs | 0.41 µs | 0.75 µs |
| `Sqrt(amount)` | 0.77 µs | 0.75 µs | 0.77 µs | 1.3 µs |
| `Exp(rate)` | 1.19 µs | 1.2 µs | 1.2 µs | 2.9 µs |
| `Log(amount)` | 2.11 µs | 2.1 µs | 2.1 µs | 5.3 µs |
| `Log10(amount)` | 2.13 µs | 2.1 µs | 2.1 µs | 5.6 µs |
| `Rootn(1 + rate, 12)` | 2.68 µs | 2.6 µs | 2.6 µs | 6.7 µs |
| `Pow(amount, rate)` | 3.36 µs | 3.3 µs | 3.3 µs | 8.6 µs |

An integer power is repeated squaring; the others go through a logarithm
series. The second pass is on the integer powers alone, and the rows it
did not touch differ from the first pass's by the spread of sessions. At
d6ca40c174, under the UBD kernel, `Nextafter` rose from 14.6 to 20.6 ns and
`Ldexp` fell from 8.5 to 7.0; the other rows are within 4% of 61de57f7d1.
Timed in place in the risk-management benchmark, an integer power takes
0.22 µs against decimal128-go's 0.25 (at `da6575c`); after the first pass it took 0.34
and was the one call in which the built-in type was the slower. The
first pass also fixed a defect of the pin before it:
`Pown(1000.5, 1000000)`, and any power of more than about a million
digits, panicked where it should return infinity.
[`docs/performance.md`](docs/performance.md#functions-beyond-arithmetic)
has what the passes changed.
They are checked three ways: against a `math/big` reference that shares no
method with them and decides exactness from the value alone (30,000
generated cases per function and width, plus the special cases); against
the decTest and Intel vectors for these operations, 3,113 of them; and on
linux/386, arm, riscv64, s390x, ppc64le and amd64 under emulation.

### Hardware

The implementation is software on every target but `linux/ppc64le`, where
the operators compile to POWER decimal instructions, tested under QEMU
only. The `s390x` backend is not implemented.
[Design decision 10](#design-decisions) has the design; neither is
required for the first software milestone.

### Implementation plan

If accepted, the implementation can be contributed
as a series of CLs to the Go repository
once the API in
[Design decisions](#design-decisions) are in place.
The author is willing to break it into smaller,
reviewable CLs and work with the Go team
on any design adjustments.

A detailed [roadmap](ROADMAP.md) describes the work
required to take the implementation from its current state
to production readiness, including CL splitting and third-party ecosystem impact.

Following the precedent set by generics, range-over-func,
and other major language changes,
the proposed rollout is:

1. **Go 1.XX**: Ship behind `GOEXPERIMENT=decimal`.
   Early adopters can opt in; the types are invisible
   to programs that do not set the flag.
2. **A later release**: Consider enabling by default after at least one
   experimental release, completed compatibility and port checks, working
   debugger support and a maintenance commitment. A release cycle alone
   is not acceptance evidence.

This gives tool authors (gopls, staticcheck, Delve, etc.)
a full release cycle to add decimal support
before the types appear in default builds.

## Open issues

1. **Widths**: The application measurements of
   [#48](https://github.com/marcelocantos/go-decimal-proposal/issues/48)
   (see [Why not just decimal128?](#why-not-just-decimal128))
   found `decimal64` slower than `decimal128` on average,
   and its storage advantage confined to working sets
   that fit a cache only at 8 bytes per value.
   The proposal keeps both widths.
   The alternative is `decimal128` alone in the first release,
   with `math/decimal` conversions between it and the decimal32 and decimal64
   interchange encodings, and `decimal64` added later if a workload needs it.
   `decimal32` is not proposed as an arithmetic type:
   no workload evidence is supplied for it,
   and it could be added later if there is demand.

2. **Performance tuning**: The kernel has been profiled and tuned
   (see [Performance](#performance)) and compared with Intel's C library,
   decNumber and the Go libraries on identical operands. Open:
   the functions added to `math/decimal` for powers, logarithms and
   roots have had two tuning passes where the kernel had several. Assembly was
   tried for the wide multiply and measured slower than inlined Go; it
   is not ruled out for a production implementation.
   POWER hardware acceleration is implemented and tested under QEMU; native
   silicon verification, hardware measurements and the s390x backend remain open;
   see [design decision 10](#design-decisions).

3. **`math/rand`**: Random decimal generation
   (analogous to `rand.Float64`) could be added
   but is not included in this proposal.

4. **`encoding/json/v2`**: Upstream's `jsonv2` experiment is on by
   default at the fork's merge base, so `encoding/json` runs on
   `encoding/json/v2` there.
   The fork adds decimal marshalers and unmarshalers to `encoding/json/v2`
   and patches `v2_inject.go` to recognize decimal kinds as numeric.
   `encoding/json/v2` has no decimal tests of its own;
   the decimal tests in `encoding/json` run through it.

5. **AI-assisted implementation**.
   This implementation was developed with extensive use
   of agentic AI.
   The AI was directed by the author
   and was instrumental in producing the volume of code
   in a short time frame.
   The generated code did not receive detailed human review
   when written.
   On 2026-10-27 a review by an AI model that had not written the code,
   an exact-arithmetic oracle, and hand-verified reproducers
   ([report](docs/audits/deep-dive-2026-10-27.md))
   found defects including an arithmetic kernel that was wrong on
   ordinary inputs.
   The kernel has since been rewritten with an oracle and conformance suite
   written separately from it,
   and reviewed by two AI reviewers that did not write the code they reviewed
   ([report](docs/audits/kernel-review-2026-10-31.md)).
   These reviews were done by AI models, not by people.
   The author welcomes help from the community.

6. **Bounded JSON number decoding**.
   Decimal128 exactly represents only values within its 34-digit coefficient
   and exponent limits. A valid JSON number can exceed either limit.
   The kernel probe's first run decoded `10000000000000000000000000000000001`
   and re-encoded `1.000000000000000000000000000000000e+34`, with no error.
   This is expected rounding, not lossless interchange.

   A future opt-in decimal128 decoder could help applications with known
   bounds. It must state its rounding and range behavior and would change
   the dynamic type of decoded values. No default change is proposed here.
   Applications requiring arbitrary JSON numeric text to survive must retain
   that text, for example with `json.Number`, or use a suitably capable
   arbitrary-precision representation. Even quantum-preserving decimal output
   does not preserve every original spelling, such as exponent letter case.

7. **NaN text.** Operators propagate a NaN's sign and payload (design
   decision 4), and `math/decimal` reads and sets payloads, but
   text carries neither.
   `ParseDecimal` reads `nan` with an optional sign and returns the canonical
   quiet NaN, and `FormatDecimal`, `fmt` and `println` write `NaN`, as
   `ParseFloat` and `FormatFloat` do apart from the sign.
   The question is whether decimal text should also carry the signalling state
   and the payload (`-sNaN42`), and if so, whether output writes them or only
   input reads them ([#50](https://github.com/marcelocantos/go-decimal-proposal/issues/50)).
   Conversions between binary and decimal formats, which do not carry payloads,
   raise the same question.
   - *For:* IEEE 754-2019 clause 5.12.1 recommends reading "snan" as a
     signalling NaN and offering a payload suffix on output, and requires that
     any such output be accepted as input.
     The General Decimal Arithmetic, decNumber and Python's `decimal` read and
     write `sNaN` and `NaN123`, and the published decimal test vectors use the
     form; the kernel already reads it for them.
     The decimal types are new, so they can conform from the start.
   - *Against:* clause 5.12.1 applies to binary formats as much as to decimal
     ones, and `float64` text does neither.
     Adopting it for decimals alone makes the two types' text differ where
     nothing about decimals calls for it, and the language definition simpler
     and consistent is worth more than conformance to a recommendation.
     Writing the form changes output that other readers, `ParseFloat` among
     them, may reject, and a program moved from `float64` would print
     differently.
     Payloads already round-trip exactly through `math/decimal`'s codecs and
     payload functions.
   - *Preference:* follow floats.
     `ParseDecimal` rejects `snan` and payloads, and output writes `NaN`.
     If Go adopts clause 5.12.1's forms, it adopts them for both types together.

8. **Experiment-off API visibility — resolved at 518d5cb6cf.**
   The implementation makes decimal opt-in at build time and conditionally
   compiles its public declarations. Off builds retain the original `go/types`
   flag values and public type universe; the decimal APIs, including the
   `strconv` parser, are absent. Decimal DWARF decoding is also gated.
   Export-data readers and standard-library source checkers retain private type
   models for implementation metadata without publishing those models through
   `Universe` or `Typ`.

9. **Functions of `math` and of `math/decimal` that the other lacks.**
   `math`'s `Modf`, `Frexp`, `Cbrt`, `Hypot`, `Log1p`, `Expm1`, `Log2`,
   `Exp2`, `Pow10` and trigonometric and special functions have no decimal
   version. Which of them this proposal adds is a decision for the
   proposal: under the rule a function `math` has is a candidate unless a
   reason (such as the radix, for `Frexp`'s power of two) says otherwise.
   In the other direction, `Pown`, `Rootn` and `Compound` (IEEE 754-2019 clause 9.2) and `Payload`,
   `NaNWithPayload` and `SignalingNaNWithPayload` (clause 9.7) are
   recommended operations that do not depend on the radix, and `math` has
   none of them for floats. The fork has them. Whether this proposal keeps
   them is a decision for the proposal: the intent is to add a decimal type,
   not to modify float, so the question is whether a decimal workload
   (compound interest, for `Compound`) is a good reason to give decimals what
   floats lack, or whether they belong to a separate proposal that would add
   them for both.

10. **Other packages with float support.** `flag` (`Float64`), `expvar`
    (`Float`) and `math/big` (`SetFloat64`) have no decimal counterpart,
    as `math/rand` has none (issue 3). They are follow-ups, not part of this
    proposal.

## Authors

Marcelo Cantos designed the language change: the types, the specification
text, the standard-library API and the decisions in this document, which are
his.

Michael Howard ([MiguelDecimal128](https://github.com/migueldecimal128);
[decimal128.com](https://www.decimal128.com),
[LinkedIn](https://www.linkedin.com/in/miguel-decimal128-howard/)) contributed
to the decimal implementation underneath it, not to the Go front end.
He designed UBD, the layout in which the prototype stores `decimal128`
([UBD](https://migueldecimal128.github.io/decimal128-www/whitepapers/ubd.html)),
and wrote its kernel in `internal/bid`, the compiler's `decimal128` fast paths
and the conversions in the runtime and `strconv`
([UBD in a Compiler](https://migueldecimal128.github.io/decimal128-www/whitepapers/ubd-go.html),
[marcelocantos/go#1](https://github.com/marcelocantos/go/pull/1), #7 and #8).
He added IEEE 754-2019's comparison and classification operations to
`math/decimal` (`TotalOrder`, `Class` and the clause 5.7.2 predicates) and
checked the kernel against the Cairo University decimal128 vectors
([marcelocantos/go#2](https://github.com/marcelocantos/go/pull/2)).
His library [decimal128-go](https://github.com/migueldecimal128/decimal128-go)
and his Go port of the UW-Madison decimal application benchmarks are the
comparison points for the prototype's performance figures.

### Where the authors differ

Michael Howard's general position is that where a choice is open, the decimal
types should follow IEEE 754-2019, so that Go leads other languages in
adopting decimal floating point.
He differs from this document on three points:

- **Widths** ([open issue 1](#open-issues)): he would release `decimal128`
  alone first, with conversions to and from the decimal32 and decimal64
  interchange encodings, and add `decimal64` when a measured workload needs it
  ([Why not just decimal128?](#why-not-just-decimal128), [#48](https://github.com/marcelocantos/go-decimal-proposal/issues/48)).
- **Hexadecimal input**: he would not read it.
  IEEE 754-2019 defines hexadecimal-significand text for binary formats only
  (clauses 5.4.3 and 5.12.3), and a decimal value has no use for a
  binary-scaled significand ([#50](https://github.com/marcelocantos/go-decimal-proposal/issues/50)).
- **NaN text** ([open issue 7](#open-issues)): he favours clause
  5.12.1's forms, reading "snan" as a signalling NaN and accepting a payload,
  as the General Decimal Arithmetic and Python's `decimal` do.

## Acknowledgements

This design document builds on
[#19787](https://go.dev/issue/19787),
originally proposed by Mura Li ([@typeless](https://github.com/typeless)) in 2017.
The discussion on that issue, dating from 2017,
shaped the direction of this proposal —
in particular the argument for built-in types over a library
and the focus on IEEE 754 conformance.
Thanks to all who contributed to that discussion.
