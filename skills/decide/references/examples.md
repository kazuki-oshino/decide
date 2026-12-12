# Worked examples

Adapt the paths, questions, and budgets to the request. Each preview below is local. The separate live steps require permission to send the selected inputs. Stop after the preview when the user asks for an estimate.

## Find code by behavior

First narrow the scope locally. Look for places where a failed upload is retried even if there is no function named "retry".

```sh
decide search --list src 'Does this code retry failed uploads?'
decide --dry-run search src 'Does this code retry failed uploads?'
```

If the proposed scope fits a ten-call budget, use the same path and question.

```sh
decide --json --usage --max-calls 10 search src 'Does this code retry failed uploads?'
```

Read matching ranges and adjacent code to distinguish a retry from an error message.

## Check a staged change against a rule

For `lint` and `qa`, a yes should indicate a problem. Custom rules replace defaults. Save this example in a temporary `review.yml` outside the files being reviewed.

```yaml
rules:
  - name: debug-output
    question: "Is there temporary debugging output that should be removed?"
  - name: ignored-error
    question: "Is a failed operation treated as a success?"
```

Preview the added lines. Use the same staged diff for both checks.

```sh
git diff --cached -- src | decide lint --list --rules review.yml
git diff --cached -- src | decide --dry-run lint --rules review.yml
```

Run the live review only if this scope is allowed.

```sh
git diff --cached -- src | decide --json --usage --max-calls 10 lint --rules review.yml
```

Exit 0 indicates a finding. Inspect the surrounding code locally because deleted lines and unchanged context were omitted.

## Compare two sets of screenshots

```sh
decide qa --list --baseline previous current
decide --dry-run qa --baseline previous current
```

Check the pairing and both images for sensitive information. A missing reference for a current image stops the plan. Screens present only in the baseline need a separate local inventory check.

```sh
decide --json --usage --max-calls 20 qa --baseline previous current
```

Open flagged pairs and verify clipping, overlap or missing controls. To find a particular screen instead, use `decide search --images current 'Is the payment screen visible?'`.

## Triage feedback

To find bug reports in text with one record per line, preview the entire stream.

```sh
decide --dry-run filter 'Does this describe a reproducible bug?' < feedback.txt
```

After checking the count and scope, keep the original line numbers in the result.

```sh
decide --json --usage --max-calls 20 filter 'Does this describe a reproducible bug?' < feedback.txt
```

If the user needs a label for every record, use one classification per record instead. For example, classify a single preselected record with this live command.

```sh
decide --json classify 'bug,feature request,question,other' < one-review.txt
```

Keep record IDs locally and record unresolved IDs separately. Count all records against the total budget before running a loop. Stop on service errors and retain completed results.
