# Research roadmap

The central question for the next experiment is whether shorter source code lowers the total cost of a **correct** change. These are proposals for contributors. Dates and release numbers are open.

## 1. Measure the path to a passing implementation

Start with the same three edits in AILang, Python and TypeScript. Change the urgency threshold, add a filter and extend the audit history. Define the required behavior and hidden tests before collecting any outputs.

- Keep the task, retry budget, model version and tool access identical across implementations.
- Account for instructions, the language guide, cached input, output, retries, tool calls and elapsed time. Record unsuccessful attempts too.
- Report first-pass success, eventual success, cost per successful task and variation across repeated trials. Separate API runtime from model generation time.

A useful first contribution is one task specification with public examples and an independent acceptance test. Model access is optional for that work.

## 2. Test how well agents edit existing code

Compare whole-file rewrites with the CLI's `focus` and `edit` operations. Include a plausible patch that passes obvious cases but fails at a boundary. Track regressions, patch size and how often a change touches unrelated functions.

## 3. Try a different application

Choose a workload with different data and business rules, such as tracking stock movements with transfers and inventory adjustments. Write a shared HTTP contract before the implementations. Publish the application, host and shared-code counts separately. Document any new built-ins added to support the workload.

## 4. Profile larger queues

Measure list and detail requests at increasing queue sizes. Identify the cost of query execution, interpretation and JSON encoding before changing the runtime. Explore pagination with the same API and tests for all three servers.

Open a [proposal](https://github.com/leandro-jm/ai-lang/issues/new?template=proposal.yml) with a concrete input, desired output and a way to check the result.
