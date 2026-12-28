# AILang Core 0.3

A program consists of function definitions, one per line. The entry point is `main`, which takes one argument supplied by the host. Each function body is a single expression. Functions cannot reassign variables, access files, or use the network. They can call functions defined later in the program. The compiler ignores blank lines and lines that start with `#`.

## Grammar

```text
function  = identifier "(" [ identifier { "," identifier } ] ")" "=" expression
atom      = integer | JSON-string | "true" | "false" | "null"
          | identifier | identifier "(" [ expressions ] ")"
          | "[" [ expressions ] "]" | "{" [ fields ] "}" | "(" expression ")"
fields    = identifier ":" expression { "," identifier ":" expression }
expressions = expression { "," expression }
postfix   = atom { "." identifier | "[" expression "]" }
unary     = ( "!" | "-" ) unary | postfix
product   = unary { ( "*" | "/" | "%" ) unary }
sum       = product { ( "+" | "-" ) product }
order     = sum { ( "<" | "<=" | ">" | ">=" ) sum }
equality  = order { ( "==" | "!=" ) order }
both      = equality { "&&" equality }
expression = both { "||" both }
```

Identifiers are case-sensitive and can contain up to 63 characters. They start with an ASCII letter or an underscore. Subsequent characters can also be digits.

## Values and operators

Integer literals use decimal notation. The supported range is −9,007,199,254,740,991 to 9,007,199,254,740,991, inclusive. Integer division truncates toward zero. A nonzero remainder has the same sign as the dividend. Arithmetic overflow raises an error. AILang does not implicitly convert between integers, strings, and booleans. The `+` operator also concatenates two strings.

Lists and strings use zero-based indexing. String lengths and indices count Unicode code points. You can access a record by field name or string key. Missing keys, invalid indices, and division by zero raise errors. Equality operators accept scalar values. Ordering comparisons require two integers or two strings.

## Built-in forms and functions

| Form | Behavior |
| --- | --- |
| `if(c,a,b)` | Evaluates only the selected branch. Logical operators also short-circuit. |
| `map(xs,x,expr)` | Produces one result per item in the original order. |
| `filter(xs,x,pred)` | Keeps items for which the boolean predicate is true. |
| `fold(xs,a,initial,x,expr)` | Accumulates values from left to right. Returns the initial value for an empty list. |
| `range(n)` | Returns the integers from 0 up to but excluding `n`. |
| `has(xs,v)` | Checks whether the scalar value `v` occurs in a list of scalars. |
| `len(x)` | Returns the number of items in a list, code points in a string, or fields in a record. |
| `sum(xs)`, `min(a,b)`, `max(a,b)` | Sums a list of integers or returns the smaller or larger of two integers. |
| `upper(s)`, `lower(s)`, `str(n)` | Uses Go's case conversion for strings or converts an integer to a string. |
| `join(xs,sep)` | Joins a list of strings using the string `sep` as the separator. |

Iteration variables are local to the body of the operation. The input collection and the initial value of `fold` are evaluated in the enclosing scope. Functions are pure and cannot capture variables from their callers. You cannot redefine built-ins as functions.

## Limits and diagnostics

The compiler accepts up to 64 KiB of source code, 256 functions, and 4,096 tokens per function. Each evaluation has a budget of one million units of work. Other limits include 128 nested calls, 100,000 items per collection, and 1 MiB per string.

Errors include `code` and `message`, plus `function`, `line`, and `column` when available. Column numbers start at 1 and count UTF-8 bytes after trimming leading and trailing whitespace from the line.

## Inspecting and editing functions

The `focus` operation returns the selected function and the signatures of functions it calls or that call it directly. It makes no attempt to infer intent. The `edit` operation replaces a single definition and preserves its signature. This prototype has no concurrency control for edits by multiple agents.

Each edit requires 1 to 128 input and expected output pairs. Passing these checks does not prove equivalence for all inputs. An incorrect change can pass if the examples miss a relevant case.
